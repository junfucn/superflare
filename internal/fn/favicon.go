package fn

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/junfuchang/superflare/config/validation"
	"github.com/junfuchang/superflare/internal/logger"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

const (
	siteIconProxyPath          = "/assets/site-icons"
	siteIconCacheGeneration    = "2026-07-primary-favicon"
	siteIconCacheDir           = "var/cache/site-icons"
	siteIconMaxBytes           = 4 * 1024 * 1024
	siteIconMaxDecodedPixels   = 4 * 1024 * 1024
	siteIconHTMLBytes          = 512 * 1024
	siteIconWarmLimit          = 16
	siteIconFetchLimit         = 64
	siteIconDecodeLimit        = 2
	siteIconRequestTimeout     = 4 * time.Second
	siteIconOverallTimeout     = SiteFaviconFetchTimeout
	siteIconHostedTimeout      = 6 * time.Second
	siteIconFailureTTL         = 5 * time.Minute
	siteIconFailureMaxEntries  = 1024
	siteIconFailureKeyMaxBytes = 256
	siteIconMissingTTL         = 45 * time.Second
	siteIconSourceCacheLimit   = 4096
	siteIconMemoryTTL          = 10 * time.Minute
	siteIconMemoryMaxEntries   = 128
	siteIconMemoryMaxBytes     = 8 * 1024 * 1024
	siteIconHostedHost         = "favicon.im"
	siteIconHostedAssetHost    = "a.favicon.im"
	siteIconHostedSourceHeader = "X-Favicon-Source"
	siteIconPrimaryHostedHost  = "icon.horse"
	siteIconPrimaryHostedCache = "max-age=2592000"
	siteIconUserAgent          = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

// SiteFaviconFetchTimeout includes waiting for a download slot and all fallbacks.
const SiteFaviconFetchTimeout = 10 * time.Second

var (
	siteIconHTTPClient = &http.Client{
		Timeout:       siteIconRequestTimeout,
		Transport:     safeSiteFaviconTransport(),
		CheckRedirect: validateSiteFaviconRedirect,
	}
	siteIconInflight      sync.Map
	siteIconFailures      siteIconFailureCache
	siteIconMissing       siteIconFailureCache
	siteIconMemory        siteIconMemoryCache
	siteIconValidated     sync.Map
	siteIconWarmLimiter   = make(chan struct{}, siteIconWarmLimit)
	siteIconFetchLimiter  = make(chan struct{}, siteIconFetchLimit)
	siteIconDecodeLimiter = make(chan struct{}, siteIconDecodeLimit)
	// siteIconCacheWriteWarning makes the read-only cache directory warning
	// appear once per process instead of once per icon.
	siteIconCacheWriteWarning sync.Once
)

// writeSiteFaviconCache is a seam for tests that need to simulate an
// unwritable cache directory.
var writeSiteFaviconCache = writeCachedSiteFavicon

var (
	errSiteFaviconSourceNotAllowed = errors.New("site favicon source is not allowed")
	errSiteFaviconRetryCooldown    = errors.New("site favicon fetch is temporarily suppressed after a recent failure")
	errSiteFaviconRedirectRejected = errors.New("site favicon redirect was rejected by policy")
)

type siteIconFailureCache struct {
	mu      sync.Mutex
	entries map[string]time.Time
}

func (c *siteIconFailureCache) Store(key string, retryAfter time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]time.Time)
	}
	if _, exists := c.entries[key]; !exists && len(c.entries) >= siteIconFailureMaxEntries {
		now := time.Now()
		for existingKey, existingRetryAfter := range c.entries {
			if !now.Before(existingRetryAfter) {
				delete(c.entries, existingKey)
			}
		}
		if len(c.entries) >= siteIconFailureMaxEntries {
			var oldestKey string
			var oldestRetryAfter time.Time
			for existingKey, existingRetryAfter := range c.entries {
				if oldestKey == "" || existingRetryAfter.Before(oldestRetryAfter) {
					oldestKey = existingKey
					oldestRetryAfter = existingRetryAfter
				}
			}
			delete(c.entries, oldestKey)
		}
	}
	c.entries[key] = retryAfter
}

func (c *siteIconFailureCache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, key)
}

func (c *siteIconFailureCache) Active(key string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	retryAfter, ok := c.entries[key]
	if !ok {
		return false
	}
	if !now.Before(retryAfter) {
		delete(c.entries, key)
		return false
	}
	return true
}

func (c *siteIconFailureCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

// siteIconMemoryEntry is a downloaded favicon that could not be persisted to
// the on-disk cache, kept in memory so the icon can still be served.
type siteIconMemoryEntry struct {
	data        []byte
	contentType string
	expires     time.Time
}

// siteIconMemoryCache is a bounded last-resort store for favicons whose cache
// file could not be written. The cache directory may be read-only (container
// image, restricted integrity level, sandboxed process token), and losing a
// writable directory must not degrade every icon to the built-in glyph: the
// download already succeeded, so the bytes are kept in memory instead.
type siteIconMemoryCache struct {
	mu         sync.Mutex
	entries    map[string]siteIconMemoryEntry
	totalBytes int
}

func (c *siteIconMemoryCache) Load(key string, now time.Time) ([]byte, string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entryLocked(key, now)
	if !ok {
		return nil, "", false
	}
	return append([]byte(nil), entry.data...), entry.contentType, true
}

// Contains checks availability without copying the image into a page render.
func (c *siteIconMemoryCache) Contains(key string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.entryLocked(key, now)
	return ok
}

func (c *siteIconMemoryCache) entryLocked(key string, now time.Time) (siteIconMemoryEntry, bool) {
	entry, ok := c.entries[key]
	if !ok {
		return siteIconMemoryEntry{}, false
	}
	if !now.Before(entry.expires) {
		c.removeLocked(key)
		return siteIconMemoryEntry{}, false
	}
	return entry, true
}

func (c *siteIconMemoryCache) Store(key string, data []byte, contentType string, now time.Time) {
	if len(data) == 0 || len(data) > siteIconMaxBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]siteIconMemoryEntry)
	}
	c.removeLocked(key)
	for len(c.entries) > 0 &&
		(len(c.entries) >= siteIconMemoryMaxEntries || c.totalBytes+len(data) > siteIconMemoryMaxBytes) {
		oldestKey := ""
		var oldestExpiry time.Time
		for existingKey, entry := range c.entries {
			if oldestKey == "" || entry.expires.Before(oldestExpiry) {
				oldestKey = existingKey
				oldestExpiry = entry.expires
			}
		}
		if oldestKey == "" {
			break
		}
		c.removeLocked(oldestKey)
	}
	c.entries[key] = siteIconMemoryEntry{data: data, contentType: contentType, expires: now.Add(siteIconMemoryTTL)}
	c.totalBytes += len(data)
}

func (c *siteIconMemoryCache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.removeLocked(key)
}

func (c *siteIconMemoryCache) removeLocked(key string) {
	entry, ok := c.entries[key]
	if !ok {
		return
	}
	delete(c.entries, key)
	c.totalBytes -= len(entry.data)
	if c.totalBytes < 0 {
		c.totalBytes = 0
	}
}

func (c *siteIconMemoryCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

// siteIconSourceEntry is the memoized result of resolving a bookmark link to
// its canonical favicon source URL.
type siteIconSourceEntry struct {
	iconURL  string
	assetURL string
	origin   bool
}

// siteIconSourceCache memoizes resolveSiteFaviconSource. The resolution only
// depends on the bookmark link, so the result never goes stale. Bookmark lists
// are small and change rarely, which keeps the cache tiny; the size guard only
// exists to bound memory for pathological inputs.
type siteIconSourceCacheStore struct {
	mu      sync.RWMutex
	entries map[string]siteIconSourceEntry
}

func (c *siteIconSourceCacheStore) Load(key string) (siteIconSourceEntry, bool) {
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	return entry, ok
}

func (c *siteIconSourceCacheStore) Store(key string, entry siteIconSourceEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]siteIconSourceEntry)
	}
	if _, exists := c.entries[key]; !exists && len(c.entries) >= siteIconSourceCacheLimit {
		clear(c.entries)
	}
	c.entries[key] = entry
}

var siteIconSources siteIconSourceCacheStore

// Both URLs depend only on the configured link. Cache availability and failure
// cooldowns still need to be checked at the time the icon is displayed.
func resolveSiteFaviconSource(bookmarkLink string) siteIconSourceEntry {
	bookmarkLink = strings.TrimSpace(bookmarkLink)
	if bookmarkLink == "" {
		return siteIconSourceEntry{}
	}
	if cached, ok := siteIconSources.Load(bookmarkLink); ok {
		return cached
	}
	var entry siteIconSourceEntry
	if u, err := url.Parse(bookmarkLink); err == nil {
		if entry.iconURL = validation.SiteFaviconURL(u); entry.iconURL != "" {
			entry.assetURL = siteIconProxyURL(entry.iconURL)
			entry.origin = u.Scheme == "https" && u.User == nil && (u.Port() == "" || u.Port() == "443") &&
				!strings.Contains(bookmarkLink, "{") && publicSiteIconHost(u) != ""
		}
	}
	siteIconSources.Store(bookmarkLink, entry)
	return entry
}

func GetSiteFaviconURL(bookmarkLink string) string {
	return resolveSiteFaviconSource(bookmarkLink).iconURL
}

func AllowOriginIcon(bookmarkLink string) bool {
	return resolveSiteFaviconSource(bookmarkLink).origin
}

func isProxyableSiteFaviconURL(iconURL string) bool {
	u, err := url.Parse(strings.TrimSpace(iconURL))
	if err != nil || u.Hostname() == "" {
		return false
	}
	if strings.TrimSpace(u.Scheme) == "" {
		return false
	}
	if u.User != nil {
		return false
	}
	return true
}

func GetSiteFaviconAssetURL(bookmarkLink string) string {
	source := resolveSiteFaviconSource(bookmarkLink)
	if source.iconURL == "" || siteFaviconFailureActive(source.iconURL) {
		return ""
	}
	return source.assetURL
}

func GetSiteFaviconAssetURLFast(bookmarkLink string) string {
	source := resolveSiteFaviconSource(bookmarkLink)
	if source.iconURL == "" || !hasValidatedSiteFaviconFast(source.iconURL) {
		return ""
	}
	return source.assetURL
}

type siteIconCacheStamp struct {
	size             int64
	modifiedUnixNano int64
}

type siteIconCacheValidation struct {
	stamp       siteIconCacheStamp
	contentType string
	etag        string
}

func validatedSiteFavicon(cachePath string, info os.FileInfo) siteIconCacheValidation {
	stamp, ok := siteIconStamp(info)
	if !ok {
		return siteIconCacheValidation{}
	}
	if value, loaded := siteIconValidated.Load(cachePath); loaded {
		if cached, ok := value.(siteIconCacheValidation); ok && cached.stamp == stamp {
			return cached
		}
	}
	return siteIconCacheValidation{}
}

func ImageETag(data []byte) string {
	return fmt.Sprintf(`W/"%x"`, sha256.Sum256(data))
}

// CachedSiteFaviconETag only reuses validators for unchanged, previously validated files.
func CachedSiteFaviconETag(iconURL string) string {
	path, err := siteFaviconCachePath(iconURL)
	if err != nil {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return validatedSiteFavicon(path, info).etag
}

func siteIconStamp(info os.FileInfo) (siteIconCacheStamp, bool) {
	if info == nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > siteIconMaxBytes {
		return siteIconCacheStamp{}, false
	}
	return siteIconCacheStamp{
		size:             info.Size(),
		modifiedUnixNano: info.ModTime().UnixNano(),
	}, true
}

func hasValidatedSiteFaviconFast(iconURL string) bool {
	// Icons served from the memory fallback are already validated by the
	// download path, and their cache file may not exist at all (unwritable
	// cache directory), so the stat-based checks below cannot see them.
	if siteIconMemory.Contains(iconURL, time.Now()) {
		return true
	}
	cachePath, err := siteFaviconCachePath(iconURL)
	if err != nil {
		return false
	}
	// Statting the cache file is far more expensive than a map lookup, and a
	// bookmark list usually resolves to the same set of links on every render.
	// Remembering recent "no cache file yet" answers for a short while keeps
	// page renders from paying one syscall per bookmark per request, while the
	// TTL (plus invalidation on write) keeps freshly fetched icons snappy.
	if siteIconMissing.Active(cachePath, time.Now()) {
		return false
	}
	info, err := os.Stat(cachePath)
	if err != nil {
		siteIconValidated.Delete(cachePath)
		if os.IsNotExist(err) {
			siteIconMissing.Store(cachePath, time.Now().Add(siteIconMissingTTL))
		}
		return false
	}
	siteIconMissing.Delete(cachePath)
	if _, ok := siteIconStamp(info); !ok {
		siteIconValidated.Delete(cachePath)
		return false
	}
	if validatedSiteFavicon(cachePath, info).contentType != "" {
		return true
	}

	select {
	case siteIconDecodeLimiter <- struct{}{}:
		defer func() { <-siteIconDecodeLimiter }()
	default:
		return false
	}
	_, _, err = readCachedSiteFaviconFile(context.Background(), cachePath, true)
	return err == nil
}

func siteIconProxyURL(iconURL string) string {
	return siteIconProxyPath + "?src=" + url.QueryEscape(iconURL)
}

func GetSiteFavicon(bookmarkLink string, fallback string) string {
	iconURL := GetSiteFaviconAssetURL(bookmarkLink)
	if iconURL == "" {
		return fallback
	}
	return `<img src="` + html.EscapeString(iconURL) + `" referrerpolicy="no-referrer" decoding="async" alt="">`
}

func GetSiteFaviconFast(bookmarkLink string, fallback string) string {
	iconURL := GetSiteFaviconAssetURLFast(bookmarkLink)
	if iconURL == "" {
		return fallback
	}
	return `<img src="` + html.EscapeString(iconURL) + `" referrerpolicy="no-referrer" decoding="async" alt="">`
}

func GetYandexFavicon(bookmarkLink string, fallback string) string {
	u, err := url.Parse(bookmarkLink)
	if err != nil || u.Hostname() == "" {
		return fallback
	}
	return `<img src="https://favicon.yandex.net/favicon/` + u.Hostname() + `/"/>`
}

func detectSiteFaviconContentType(data []byte, _ string) (string, bool) {
	svgData := bytes.TrimSpace(data)
	svgData = bytes.TrimPrefix(svgData, []byte{0xef, 0xbb, 0xbf})
	svgData = bytes.TrimSpace(svgData)
	if len(svgData) == 0 {
		return "", false
	}

	if svgData[0] == '<' && isStandaloneSVGDocument(svgData) {
		return "image/svg+xml", true
	}
	if bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return detectDecodedSiteFavicon(data, "png", "image/png")
	}
	if len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return detectDecodedSiteFavicon(data, "jpeg", "image/jpeg")
	}
	if bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")) {
		return detectDecodedSiteFavicon(data, "gif", "image/gif")
	}
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return detectDecodedSiteFavicon(data, "webp", "image/webp")
	}
	if bytes.HasPrefix(data, []byte("BM")) {
		return detectDecodedSiteFavicon(data, "bmp", "image/bmp")
	}
	if validSiteFaviconICO(data, 1) {
		return "image/x-icon", true
	}
	if validSiteFaviconICO(data, 2) {
		return "image/x-icon", true
	}
	return "", false
}

func siteFaviconTransparency(data []byte) (bool, bool) {
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return false, false
	}
	bounds := decoded.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, alpha := decoded.At(x, y).RGBA()
			if alpha < 0xffff {
				return true, true
			}
		}
	}
	return false, true
}

func siteFaviconTransparencyContext(ctx context.Context, data []byte) (bool, bool, error) {
	if err := acquireSiteIconDecodeSlot(ctx); err != nil {
		return false, false, err
	}
	defer func() { <-siteIconDecodeLimiter }()
	hasTransparency, known := siteFaviconTransparency(data)
	return hasTransparency, known, nil
}

func isStandaloneSVGDocument(data []byte) bool {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	foundRoot := false
	closedRoot := false
	depth := 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return foundRoot && closedRoot && depth == 0
		}
		if err != nil {
			return false
		}
		switch current := token.(type) {
		case xml.StartElement:
			if !foundRoot {
				if current.Name.Local != "svg" ||
					(current.Name.Space != "" && current.Name.Space != "http://www.w3.org/2000/svg") {
					return false
				}
				foundRoot = true
			} else if closedRoot {
				return false
			}
			depth++
		case xml.EndElement:
			if !foundRoot || closedRoot || depth == 0 {
				return false
			}
			depth--
			if depth == 0 {
				closedRoot = true
			}
		case xml.CharData:
			if (!foundRoot || closedRoot) && len(bytes.TrimSpace(current)) != 0 {
				return false
			}
		}
	}
}

func detectDecodedSiteFavicon(data []byte, expectedFormat string, contentType string) (string, bool) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != expectedFormat || config.Width <= 0 || config.Height <= 0 {
		return "", false
	}
	if uint64(config.Width)*uint64(config.Height) > uint64(siteIconMaxDecodedPixels) {
		return "", false
	}
	decoded, format, err := image.Decode(bytes.NewReader(data))
	if err != nil || format != expectedFormat || decoded.Bounds().Dx() <= 0 || decoded.Bounds().Dy() <= 0 {
		return "", false
	}
	return contentType, true
}

func validSiteFaviconICO(data []byte, expectedType uint16) bool {
	if len(data) < 6 || binary.LittleEndian.Uint16(data[0:2]) != 0 || binary.LittleEndian.Uint16(data[2:4]) != expectedType {
		return false
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	directoryEnd := 6 + count*16
	if count == 0 || directoryEnd > len(data) {
		return false
	}
	for index := 0; index < count; index++ {
		entry := data[6+index*16 : 6+(index+1)*16]
		size := binary.LittleEndian.Uint32(entry[8:12])
		offset := binary.LittleEndian.Uint32(entry[12:16])
		end := uint64(offset) + uint64(size)
		if size == 0 || uint64(offset) < uint64(directoryEnd) || end > uint64(len(data)) {
			return false
		}
		payload := data[int(offset):int(end)]
		if bytes.HasPrefix(payload, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
			if _, ok := detectDecodedSiteFavicon(payload, "png", "image/png"); !ok {
				return false
			}
		} else if !validSiteFaviconICOBitmap(payload) {
			return false
		}
	}
	return true
}

func validSiteFaviconICOBitmap(data []byte) bool {
	if len(data) < 12 {
		return false
	}
	headerSize := int(binary.LittleEndian.Uint32(data[0:4]))
	if headerSize == 12 {
		width := uint64(binary.LittleEndian.Uint16(data[4:6]))
		encodedHeight := uint64(binary.LittleEndian.Uint16(data[6:8]))
		planes := binary.LittleEndian.Uint16(data[8:10])
		bitsPerPixel := binary.LittleEndian.Uint16(data[10:12])
		if width == 0 || encodedHeight == 0 || encodedHeight%2 != 0 || planes != 1 || !validSiteFaviconICOBitDepth(bitsPerPixel) {
			return false
		}
		paletteBytes := uint64(0)
		if bitsPerPixel <= 8 {
			paletteBytes = uint64(1<<bitsPerPixel) * 3
		}
		return validSiteFaviconICOBitmapDataLength(data, uint64(headerSize)+paletteBytes, width, encodedHeight/2, bitsPerPixel)
	}
	if headerSize < 40 || headerSize > len(data) {
		return false
	}
	width := int64(int32(binary.LittleEndian.Uint32(data[4:8])))
	encodedHeight := int64(int32(binary.LittleEndian.Uint32(data[8:12])))
	planes := binary.LittleEndian.Uint16(data[12:14])
	bitsPerPixel := binary.LittleEndian.Uint16(data[14:16])
	compression := binary.LittleEndian.Uint32(data[16:20])
	if width <= 0 || encodedHeight == 0 || planes != 1 || !validSiteFaviconICOBitDepth(bitsPerPixel) ||
		(compression != 0 && compression != 3) {
		return false
	}
	if encodedHeight < 0 {
		encodedHeight = -encodedHeight
	}
	if encodedHeight%2 != 0 {
		return false
	}
	pixelOffset := uint64(headerSize)
	if compression == 3 && headerSize == 40 {
		pixelOffset += 12
	}
	if bitsPerPixel <= 8 {
		paletteCount := uint64(binary.LittleEndian.Uint32(data[32:36]))
		maximumPaletteCount := uint64(1 << bitsPerPixel)
		if paletteCount == 0 {
			paletteCount = maximumPaletteCount
		} else if paletteCount > maximumPaletteCount {
			return false
		}
		pixelOffset += paletteCount * 4
	}
	return validSiteFaviconICOBitmapDataLength(data, pixelOffset, uint64(width), uint64(encodedHeight/2), bitsPerPixel)
}

func validSiteFaviconICOBitDepth(bitsPerPixel uint16) bool {
	switch bitsPerPixel {
	case 1, 4, 8, 16, 24, 32:
		return true
	default:
		return false
	}
}

func validSiteFaviconICOBitmapDataLength(data []byte, pixelOffset uint64, width uint64, height uint64, bitsPerPixel uint16) bool {
	if width == 0 || height == 0 || width*height > uint64(siteIconMaxDecodedPixels) || pixelOffset > uint64(len(data)) {
		return false
	}
	xorRowBytes := ((width*uint64(bitsPerPixel) + 31) / 32) * 4
	andMaskRowBytes := ((width + 31) / 32) * 4
	xorEnd := pixelOffset + xorRowBytes*height
	if xorEnd > uint64(len(data)) {
		return false
	}
	if xorEnd == uint64(len(data)) {
		return true
	}
	return xorEnd+andMaskRowBytes*height <= uint64(len(data))
}

func WarmSiteFavicon(bookmarkLink string) {
	iconURL := GetSiteFaviconURL(bookmarkLink)
	WarmSiteFaviconURL(iconURL)
}

func WarmSiteFaviconURL(iconURL string) {
	if !isProxyableSiteFaviconURL(iconURL) {
		return
	}
	if _, _, err := readCachedSiteFavicon(iconURL); err == nil {
		return
	}
	select {
	case siteIconWarmLimiter <- struct{}{}:
	default:
		return
	}
	go func() {
		defer func() { <-siteIconWarmLimiter }()
		ctx, cancel := context.WithTimeout(context.Background(), siteIconOverallTimeout)
		defer cancel()
		ctx = withSiteIconOrigin(ctx, iconURL)
		_, _, _ = fetchAndCacheSiteFavicon(ctx, iconURL)
	}()
}

func ReadCachedPublicSiteFavicon(iconURL string) ([]byte, string, error) {
	if !isProxyableSiteFaviconURL(iconURL) {
		return nil, "", fmt.Errorf("unsupported site favicon url")
	}
	return readCachedSiteFavicon(iconURL)
}

func FetchPublicSiteFavicon(iconURL string) ([]byte, string, error) {
	return FetchPublicSiteFaviconContext(context.Background(), iconURL)
}

func FetchPublicSiteFaviconContext(ctx context.Context, iconURL string) ([]byte, string, error) {
	if !isProxyableSiteFaviconURL(iconURL) {
		return nil, "", fmt.Errorf("unsupported site favicon url")
	}
	ctx, cancel := context.WithTimeout(ctx, siteIconOverallTimeout)
	defer cancel()
	ctx = withSiteIconOrigin(ctx, iconURL)
	return fetchAndCacheSiteFavicon(ctx, iconURL)
}

func siteFaviconFailureActive(iconURL string) bool {
	return siteIconFailures.Active(siteFaviconFailureKey(iconURL), time.Now())
}

func recordSiteFaviconFailure(iconURL string) {
	// Clone so a trimmed URL does not retain a larger request string.
	siteIconFailures.Store(strings.Clone(siteFaviconFailureKey(iconURL)), time.Now().Add(siteIconFailureTTL))
}

func clearSiteFaviconFailure(iconURL string) {
	siteIconFailures.Delete(siteFaviconFailureKey(iconURL))
}

func siteFaviconFailureKey(iconURL string) string {
	iconURL = strings.TrimSpace(iconURL)
	// Avoid hashing each bookmark during rendering. Long request URLs still
	// use bounded keys so the failure cache cannot retain oversized strings.
	if len(iconURL) > siteIconFailureKeyMaxBytes {
		return siteFaviconCacheKey(iconURL)
	}
	return iconURL
}

func fetchAndCacheSiteFavicon(ctx context.Context, iconURL string) ([]byte, string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if data, contentType, err := readCachedSiteFaviconContext(ctx, iconURL); err == nil {
		return data, contentType, nil
	} else if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	// A favicon that was downloaded but could not be written to the cache
	// directory still lives in memory; serve it rather than re-downloading it
	// on every request.
	if data, contentType, ok := siteIconMemory.Load(iconURL, time.Now()); ok {
		return data, contentType, nil
	}
	if siteFaviconFailureActive(iconURL) {
		return nil, "", errSiteFaviconRetryCooldown
	}

	key := siteFaviconCacheKey(iconURL)
	wait := make(chan struct{})
	actual, loaded := siteIconInflight.LoadOrStore(key, wait)
	if loaded {
		ch, ok := actual.(chan struct{})
		if ok {
			select {
			case <-ch:
			case <-ctx.Done():
				return nil, "", ctx.Err()
			}
		}
		data, contentType, err := readCachedSiteFaviconContext(ctx, iconURL)
		if err != nil {
			if memoryData, memoryContentType, ok := siteIconMemory.Load(iconURL, time.Now()); ok {
				return memoryData, memoryContentType, nil
			}
		}
		if err != nil && siteFaviconFailureActive(iconURL) {
			return nil, "", errSiteFaviconRetryCooldown
		}
		return data, contentType, err
	}

	defer close(wait)
	defer siteIconInflight.Delete(key)
	select {
	case siteIconFetchLimiter <- struct{}{}:
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	defer func() { <-siteIconFetchLimiter }()
	if siteFaviconFailureActive(iconURL) {
		return nil, "", errSiteFaviconRetryCooldown
	}

	data, contentType, err := downloadSiteFavicon(ctx, iconURL)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			recordSiteFaviconFailure(iconURL)
		}
		return nil, "", err
	}
	if err := writeSiteFaviconCache(iconURL, data); err != nil {
		// The download succeeded; only persisting it failed. A read-only cache
		// directory (container image, restricted process token, sandbox) must
		// not turn every icon into the built-in fallback glyph, so keep the
		// bytes in memory and serve them from there until the process exits.
		siteIconCacheWriteWarning.Do(func() {
			logger.GetLogger().Warn("站点图标缓存目录不可写，图标将仅缓存在内存中（重启后需重新抓取）",
				"error", err, "cache_dir", siteIconCacheDir)
		})
		siteIconMemory.Store(iconURL, data, contentType, time.Now())
		clearSiteFaviconFailure(iconURL)
		return data, contentType, nil
	}
	// A write invalidates any memory copy: the on-disk cache is authoritative
	// from now on, and the memory copy must not outlive a cache rewrite.
	siteIconMemory.Delete(iconURL)
	clearSiteFaviconFailure(iconURL)
	return data, contentType, nil
}

func downloadSiteFavicon(ctx context.Context, iconURL string) ([]byte, string, error) {
	data, contentType, err := downloadSiteFaviconDirect(ctx, iconURL)
	if err == nil {
		return data, contentType, nil
	}
	if !isRootHTTPFaviconURL(iconURL) {
		return nil, "", err
	}
	if isDefinitiveSiteFaviconDNSNotFound(err) {
		return nil, "", fmt.Errorf("favicon host does not resolve: %w", err)
	}
	attemptErrors := []error{fmt.Errorf("direct favicon fetch failed: %w", err)}
	providerAttempted := false
	if shouldPreferHostedSiteFavicon(err) {
		providerAttempted = true
		if data, contentType, hostedErr := downloadHostedSiteFavicon(ctx, iconURL); hostedErr == nil {
			return data, contentType, nil
		} else {
			attemptErrors = append(attemptErrors, fmt.Errorf("verified hosted favicon recovery failed: %w", hostedErr))
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, "", errors.Join(append(attemptErrors, err)...)
	}

	discoveredURLs, discoverErr := discoverSiteFaviconFromHTML(ctx, iconURL)
	if discoverErr == nil {
		for _, discoveredURL := range discoveredURLs {
			if discoveredURL == iconURL {
				continue
			}
			data, contentType, discoveredErr := downloadSiteFaviconDirect(ctx, discoveredURL)
			if discoveredErr == nil {
				return data, contentType, nil
			}
			attemptErrors = append(attemptErrors, fmt.Errorf("html favicon fetch failed: %w", discoveredErr))
		}
	} else if discoverErr != nil {
		attemptErrors = append(attemptErrors, fmt.Errorf("html favicon discovery failed: %w", discoverErr))
	}
	if !providerAttempted {
		if data, contentType, hostedErr := downloadHostedSiteFavicon(ctx, iconURL); hostedErr == nil {
			return data, contentType, nil
		} else {
			attemptErrors = append(attemptErrors, fmt.Errorf("verified hosted favicon recovery failed: %w", hostedErr))
		}
	}

	return nil, "", errors.Join(attemptErrors...)
}

func isDefinitiveSiteFaviconDNSNotFound(err error) bool {
	var dnsErr *net.DNSError
	return errors.As(err, &dnsErr) && dnsErr.IsNotFound
}

func shouldPreferHostedSiteFavicon(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errSiteFaviconRedirectRejected) {
		return false
	}
	err = unwrapSiteFaviconURLError(err)
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var networkErr net.Error
	if errors.As(err, &networkErr) {
		return true
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var certificateErr *tls.CertificateVerificationError
	if errors.As(err, &certificateErr) {
		return true
	}
	var recordHeaderErr tls.RecordHeaderError
	return errors.As(err, &recordHeaderErr)
}

func unwrapSiteFaviconURLError(err error) error {
	for {
		var urlErr *url.Error
		if !errors.As(err, &urlErr) || urlErr == nil || urlErr.Err == nil || urlErr.Err == err {
			return err
		}
		err = urlErr.Err
	}
}

func downloadHostedSiteFavicon(ctx context.Context, rootIconURL string) ([]byte, string, error) {
	hostedURL := hostedSiteFaviconURL(rootIconURL)
	if hostedURL == "" {
		return nil, "", fmt.Errorf("verified hosted favicon recovery is unavailable")
	}
	data, contentType, err := downloadSiteFaviconWithClient(ctx, hostedURL, hostedSiteFaviconHTTPClient(), validateHostedSiteFaviconResponse)
	if err != nil {
		return nil, "", err
	}
	data, contentType = refineOpaqueHostedSiteFavicon(ctx, rootIconURL, data, contentType)
	return data, contentType, nil
}

func refineOpaqueHostedSiteFavicon(ctx context.Context, rootIconURL string, data []byte, contentType string) ([]byte, string) {
	hasTransparency, known, err := siteFaviconTransparencyContext(ctx, data)
	if err != nil || !known || hasTransparency {
		return data, contentType
	}
	primaryURL := primaryHostedSiteFaviconURL(rootIconURL)
	if primaryURL == "" {
		return data, contentType
	}
	primaryData, primaryType, err := downloadSiteFaviconWithClient(
		ctx,
		primaryURL,
		primaryHostedSiteFaviconHTTPClient(),
		validatePrimaryHostedSiteFaviconResponse,
	)
	if err != nil {
		return data, contentType
	}
	primaryHasTransparency, primaryKnown, err := siteFaviconTransparencyContext(ctx, primaryData)
	if err != nil || !primaryKnown || !primaryHasTransparency {
		return data, contentType
	}
	return primaryData, primaryType
}

func downloadSiteFaviconDirect(ctx context.Context, iconURL string) ([]byte, string, error) {
	if len(iconURL) >= 5 && strings.EqualFold(iconURL[:5], "data:") {
		return decodeSiteFaviconDataURL(ctx, iconURL)
	}
	return downloadSiteFaviconWithClient(ctx, iconURL, siteIconHTTPClient, nil)
}

func decodeSiteFaviconDataURL(ctx context.Context, iconURL string) ([]byte, string, error) {
	if len(iconURL) > siteIconMaxBytes*4+1024 {
		return nil, "", fmt.Errorf("favicon data URL too large")
	}
	u, err := url.Parse(iconURL)
	if err != nil || u.Scheme != "data" || u.Opaque == "" {
		return nil, "", fmt.Errorf("invalid favicon data URL")
	}
	metadata, payload, ok := strings.Cut(u.Opaque, ",")
	if !ok {
		return nil, "", fmt.Errorf("invalid favicon data URL payload")
	}
	encoded := strings.HasSuffix(strings.ToLower(metadata), ";base64")
	if encoded {
		metadata = metadata[:len(metadata)-len(";base64")]
	}
	mediaType, _, err := mime.ParseMediaType(metadata)
	if err != nil || !strings.HasPrefix(mediaType, "image/") {
		return nil, "", fmt.Errorf("unsupported favicon data URL media type")
	}
	payload, err = url.PathUnescape(payload)
	if err != nil {
		return nil, "", fmt.Errorf("decode favicon data URL: %w", err)
	}
	var reader io.Reader = strings.NewReader(payload)
	if encoded {
		reader = base64.NewDecoder(base64.StdEncoding, reader)
	}
	data, err := io.ReadAll(io.LimitReader(reader, siteIconMaxBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("decode favicon data URL: %w", err)
	}
	if len(data) == 0 || len(data) > siteIconMaxBytes {
		return nil, "", fmt.Errorf("invalid favicon data URL size")
	}
	if err := acquireSiteIconDecodeSlot(ctx); err != nil {
		return nil, "", err
	}
	defer func() { <-siteIconDecodeLimiter }()
	contentType, ok := detectSiteFaviconContentType(data, mediaType)
	if !ok {
		return nil, "", fmt.Errorf("invalid favicon data URL image")
	}
	return data, contentType, nil
}

func downloadSiteFaviconWithClient(
	ctx context.Context,
	iconURL string,
	client *http.Client,
	validateResponse func(*http.Response) error,
) ([]byte, string, error) {
	if err := validateSiteFaviconSource(iconURL); err != nil {
		return nil, "", err
	}
	if client == nil {
		return nil, "", fmt.Errorf("site favicon HTTP client is unavailable")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, iconURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", siteIconUserAgent)
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, "", fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}
	if validateResponse != nil {
		if err := validateResponse(resp); err != nil {
			return nil, "", err
		}
	}

	reader := io.LimitReader(resp.Body, siteIconMaxBytes+1)
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, "", err
	}
	if len(data) == 0 {
		return nil, "", fmt.Errorf("empty favicon response")
	}
	if len(data) > siteIconMaxBytes {
		return nil, "", fmt.Errorf("favicon too large")
	}

	if err := acquireSiteIconDecodeSlot(ctx); err != nil {
		return nil, "", err
	}
	defer func() { <-siteIconDecodeLimiter }()
	contentType, ok := detectSiteFaviconContentType(data, resp.Header.Get("Content-Type"))
	if !ok {
		return nil, "", fmt.Errorf("unexpected content type: %s", contentType)
	}

	return data, contentType, nil
}

func isRootHTTPFaviconURL(iconURL string) bool {
	u, err := url.Parse(strings.TrimSpace(iconURL))
	if err != nil || u == nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.Path == "/favicon.ico"
}

func hostedSiteFaviconURL(rootIconURL string) string {
	host := siteFaviconProviderHostname(rootIconURL)
	if host == "" {
		return ""
	}
	query := url.Values{"throw-error-on-404": {"true"}}
	return (&url.URL{
		Scheme:   "https",
		Host:     siteIconHostedHost,
		Path:     "/" + host,
		RawQuery: query.Encode(),
	}).String()
}

func primaryHostedSiteFaviconURL(rootIconURL string) string {
	host := siteFaviconProviderHostname(rootIconURL)
	if host == "" {
		return ""
	}
	return (&url.URL{
		Scheme: "https",
		Host:   siteIconPrimaryHostedHost,
		Path:   "/icon/" + host,
	}).String()
}

func siteFaviconProviderHostname(rootIconURL string) string {
	u, err := url.Parse(strings.TrimSpace(rootIconURL))
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return publicSiteIconHost(u)
}

func publicSiteIconHost(u *url.URL) string {
	host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(u.Hostname())), ".")
	if host == "" || HostLooksLocalNetwork(host) || net.ParseIP(host) != nil || isReservedSiteFaviconHost(host) {
		return ""
	}
	return host
}

func isReservedSiteFaviconHost(host string) bool {
	if host == "example.com" || host == "example.net" || host == "example.org" ||
		strings.HasSuffix(host, ".example.com") || strings.HasSuffix(host, ".example.net") || strings.HasSuffix(host, ".example.org") {
		return true
	}
	return strings.HasSuffix(host, ".invalid") || strings.HasSuffix(host, ".test") || strings.HasSuffix(host, ".example") ||
		strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".onion") || strings.HasSuffix(host, ".alt")
}

func isTrustedHostedSiteFaviconSource(source string) bool {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "origin", "cache-fresh", "cache-stale":
		return true
	default:
		return false
	}
}

func validateHostedSiteFaviconResponse(resp *http.Response) error {
	if resp == nil {
		return fmt.Errorf("invalid hosted favicon response")
	}
	if resp.Request == nil || !isAllowedHostedSiteFaviconURL(resp.Request.URL) {
		return fmt.Errorf("hosted favicon response URL is not allowed")
	}
	sources := resp.Header.Values(siteIconHostedSourceHeader)
	if len(sources) != 1 {
		return fmt.Errorf("hosted favicon response must contain exactly one source header")
	}
	source := sources[0]
	if !isTrustedHostedSiteFaviconSource(source) {
		return fmt.Errorf("untrusted hosted favicon source: %q", strings.TrimSpace(source))
	}
	return nil
}

func validatePrimaryHostedSiteFaviconResponse(resp *http.Response) error {
	if resp == nil {
		return fmt.Errorf("invalid primary hosted favicon response")
	}
	if resp.Request == nil || !isAllowedPrimaryHostedSiteFaviconURL(resp.Request.URL) {
		return fmt.Errorf("primary hosted favicon response URL is not allowed")
	}
	cacheValues := resp.Header.Values("CDN-Cache-Control")
	if len(cacheValues) != 1 || strings.TrimSpace(cacheValues[0]) != siteIconPrimaryHostedCache {
		return fmt.Errorf("primary hosted favicon source metadata is not trusted")
	}
	etags := resp.Header.Values("ETag")
	if len(etags) != 1 || !validSiteFaviconEntityTag(etags[0]) {
		return fmt.Errorf("primary hosted favicon ETag is not trusted")
	}
	return nil
}

func validSiteFaviconEntityTag(value string) bool {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "W/") {
		value = value[2:]
	}
	if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
		return false
	}
	for index := 1; index < len(value)-1; index++ {
		char := value[index]
		if char == 0x21 || (char >= 0x23 && char <= 0x7e) || char >= 0x80 {
			continue
		}
		return false
	}
	return true
}

func validateSiteFaviconRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return fmt.Errorf("%w: stopped after too many redirects", errSiteFaviconRedirectRejected)
	}
	if req == nil || req.URL == nil {
		return fmt.Errorf("%w: invalid redirect URL", errSiteFaviconRedirectRejected)
	}
	if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
		return fmt.Errorf("%w: unsupported redirect scheme", errSiteFaviconRedirectRejected)
	}
	if err := validateSiteFaviconSource(req.URL.String()); err != nil {
		return fmt.Errorf("%w: %w", errSiteFaviconRedirectRejected, err)
	}
	ctx := req.Context()
	if _, err := netip.ParseAddr(req.URL.Hostname()); err == nil || HostLooksLocalNetwork(req.URL.Hostname()) {
		if err := validateSiteIconDestination(ctx, req.URL); err != nil {
			return fmt.Errorf("%w: %w", errSiteFaviconRedirectRejected, err)
		}
	}
	return nil
}

func validateHostedSiteFaviconRedirect(req *http.Request, via []*http.Request) error {
	if len(via) == 0 {
		return fmt.Errorf("hosted favicon redirect is missing its initial request")
	}
	if len(via) >= 5 {
		return fmt.Errorf("stopped after too many hosted favicon redirects")
	}
	if req == nil || req.URL == nil || via[0] == nil || via[0].URL == nil {
		return fmt.Errorf("invalid hosted favicon redirect URL")
	}
	if !isAllowedHostedSiteFaviconURL(req.URL) || !isAllowedHostedSiteFaviconURL(via[0].URL) {
		return fmt.Errorf("hosted favicon redirect target is not allowed")
	}
	if req.URL.EscapedPath() != via[0].URL.EscapedPath() || req.URL.RawQuery != via[0].URL.RawQuery {
		return fmt.Errorf("hosted favicon redirect changed the requested domain")
	}
	return nil
}

func validatePrimaryHostedSiteFaviconRedirect(_ *http.Request, _ []*http.Request) error {
	return fmt.Errorf("primary hosted favicon redirects are not allowed")
}

func isAllowedHostedSiteFaviconURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host != siteIconHostedHost && host != siteIconHostedAssetHost {
		return false
	}
	if port := strings.TrimSpace(u.Port()); port != "" && port != "443" {
		return false
	}
	query := u.Query()
	return len(query) == 1 && len(query["throw-error-on-404"]) == 1 && query.Get("throw-error-on-404") == "true"
}

func isAllowedPrimaryHostedSiteFaviconURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.Host != siteIconPrimaryHostedHost || u.User != nil || u.Port() != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	host := strings.TrimPrefix(u.Path, "/icon/")
	if host == "" || strings.Contains(host, "/") || u.EscapedPath() != "/icon/"+host {
		return false
	}
	return siteFaviconProviderHostname("https://"+host+"/favicon.ico") == host
}

func hostedSiteFaviconHTTPClient() *http.Client {
	client := *siteIconHTTPClient
	client.Timeout = siteIconHostedTimeout
	client.CheckRedirect = validateHostedSiteFaviconRedirect
	return &client
}

func primaryHostedSiteFaviconHTTPClient() *http.Client {
	client := *siteIconHTTPClient
	client.CheckRedirect = validatePrimaryHostedSiteFaviconRedirect
	return &client
}

func validateSiteFaviconSource(iconURL string) error {
	u, err := url.Parse(strings.TrimSpace(iconURL))
	if err != nil || u == nil || u.Hostname() == "" {
		return fmt.Errorf("%w: invalid URL", errSiteFaviconSourceNotAllowed)
	}
	if strings.TrimSpace(u.Scheme) == "" {
		return fmt.Errorf("%w: missing scheme", errSiteFaviconSourceNotAllowed)
	}
	if u.User != nil {
		return fmt.Errorf("%w: userinfo is not supported", errSiteFaviconSourceNotAllowed)
	}
	return nil
}

func readCachedSiteFavicon(iconURL string) ([]byte, string, error) {
	return readCachedSiteFaviconContext(context.Background(), iconURL)
}

func readCachedSiteFaviconContext(ctx context.Context, iconURL string) ([]byte, string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	cachePath, err := siteFaviconCachePath(iconURL)
	if err != nil {
		return nil, "", err
	}
	return readCachedSiteFaviconFile(ctx, cachePath, false)
}

func readCachedSiteFaviconFile(ctx context.Context, cachePath string, decodeSlotHeld bool) ([]byte, string, error) {
	file, err := os.Open(cachePath)
	if err != nil {
		siteIconValidated.Delete(cachePath)
		return nil, "", err
	}
	info, statErr := file.Stat()
	data, readErr := io.ReadAll(io.LimitReader(file, siteIconMaxBytes+1))
	closeErr := file.Close()
	if statErr != nil {
		siteIconValidated.Delete(cachePath)
		return nil, "", statErr
	}
	if readErr != nil {
		siteIconValidated.Delete(cachePath)
		return nil, "", readErr
	}
	if closeErr != nil {
		siteIconValidated.Delete(cachePath)
		return nil, "", closeErr
	}
	if len(data) > siteIconMaxBytes {
		siteIconValidated.Delete(cachePath)
		_ = os.Remove(cachePath)
		return nil, "", fmt.Errorf("cached favicon too large")
	}
	if cached := validatedSiteFavicon(cachePath, info); cached.contentType != "" && int64(len(data)) == info.Size() {
		return data, cached.contentType, nil
	}
	if !decodeSlotHeld {
		if err := acquireSiteIconDecodeSlot(ctx); err != nil {
			return nil, "", err
		}
		defer func() { <-siteIconDecodeLimiter }()
	}
	contentType, ok := detectSiteFaviconContentType(data, "")
	if !ok {
		siteIconValidated.Delete(cachePath)
		_ = os.Remove(cachePath)
		return nil, "", fmt.Errorf("unexpected cached content type")
	}
	if stamp, ok := siteIconStamp(info); ok && stamp.size == int64(len(data)) {
		siteIconValidated.Store(cachePath, siteIconCacheValidation{stamp: stamp, contentType: contentType, etag: ImageETag(data)})
	}
	return data, contentType, nil
}

func acquireSiteIconDecodeSlot(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case siteIconDecodeLimiter <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func writeCachedSiteFavicon(iconURL string, data []byte) error {
	cachePath, err := siteFaviconCachePath(iconURL)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(cachePath), 0755); err != nil {
		return err
	}
	err = writeSiteFaviconCacheAtomic(cachePath, data)
	if err == nil {
		// A fresh cache file makes the short-lived "known missing" memo stale.
		siteIconMissing.Delete(cachePath)
		siteIconValidated.Delete(cachePath)
	}
	return err
}

// siteIconCachePaths memoizes siteFaviconCachePath, which otherwise costs a
// SHA-256 of the source URL plus a filepath.Join (which cleans and re-allocates
// the whole path) for every bookmark on every render. Entries remember the
// working directory they were derived from, so a changed working directory
// (tests chdir constantly) transparently recomputes instead of returning a
// stale absolute path.
var siteIconCachePaths struct {
	mu      sync.RWMutex
	entries map[string]siteIconCachePathEntry
}

type siteIconCachePathEntry struct {
	root      string
	cachePath string
}

func cachedSiteFaviconCachePath(root string, iconURL string) string {
	siteIconCachePaths.mu.RLock()
	entry, ok := siteIconCachePaths.entries[iconURL]
	siteIconCachePaths.mu.RUnlock()
	if ok && entry.root == root {
		return entry.cachePath
	}
	return ""
}

func siteFaviconCachePath(iconURL string) (string, error) {
	root, err := GetWorkDirE()
	if err != nil {
		return "", err
	}
	if cachePath := cachedSiteFaviconCachePath(root, iconURL); cachePath != "" {
		return cachePath, nil
	}
	cachePath := filepath.Join(root, siteIconCacheDir, siteFaviconCacheKey(iconURL)+".bin")
	siteIconCachePaths.mu.Lock()
	if siteIconCachePaths.entries == nil {
		siteIconCachePaths.entries = make(map[string]siteIconCachePathEntry)
	}
	if _, exists := siteIconCachePaths.entries[iconURL]; !exists && len(siteIconCachePaths.entries) >= siteIconSourceCacheLimit {
		clear(siteIconCachePaths.entries)
	}
	siteIconCachePaths.entries[iconURL] = siteIconCachePathEntry{root: root, cachePath: cachePath}
	siteIconCachePaths.mu.Unlock()
	return cachePath, nil
}

func siteFaviconCacheKey(iconURL string) string {
	normalizedURL := strings.TrimSpace(iconURL)
	sum := sha256.Sum256([]byte(siteIconCacheGeneration + "\x00" + normalizedURL))
	return fmt.Sprintf("%x", sum)
}

func SiteFaviconCacheKeyForTest(iconURL string) string {
	return siteFaviconCacheKey(iconURL)
}

func writeSiteFaviconCacheAtomic(cachePath string, data []byte) error {
	dir := filepath.Dir(cachePath)
	temp, err := os.CreateTemp(dir, "."+filepath.Base(cachePath)+".tmp-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	cleanup := func() {
		_ = temp.Close()
		_ = os.Remove(tempPath)
	}

	if _, err := temp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := temp.Chmod(0644); err != nil {
		cleanup()
		return err
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempPath)
		return err
	}
	if err := os.Rename(tempPath, cachePath); err != nil {
		_ = os.Remove(tempPath)
		return err
	}
	return nil
}
