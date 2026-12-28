package data

import (
	"fmt"
	"log"
	"net/url"
	"slices"
	"strings"

	"gopkg.in/yaml.v2"

	"github.com/junfuchang/superflare/config/model"
	"github.com/junfuchang/superflare/config/validation"
)

func initBookmarksLocked(filePath string, isFavorite bool) (result model.Bookmarks, err error) {
	defaultName := "bookmarks.yml"
	if isFavorite {
		defaultName = "apps.yml"
	}

	result, out, err := loadDefaultBookmarksConfig(defaultName, isFavorite)
	if err != nil {
		return result, err
	}

	if err := saveFileLocked(filePath, out); err != nil {
		log.Println("save default bookmarks failed")
		return result, fmt.Errorf("save default bookmarks failed: %w", err)
	}

	return result, nil
}

func saveBookmarksToYamlFile(name string, data model.Bookmarks, isFavorite bool) error {
	if err := validateBookmarks(data, isFavorite); err != nil {
		return err
	}

	out, err := yaml.Marshal(data)
	if err != nil {
		log.Println("marshal bookmarks failed", name)
		return fmt.Errorf("marshal bookmarks %s failed: %w", name, err)
	}

	filePath, err := configPath(name)
	if err != nil {
		return err
	}
	if err := saveFileLocked(filePath, out); err != nil {
		log.Println("save bookmarks failed", name)
		return fmt.Errorf("save bookmarks %s failed: %w", name, err)
	}
	invalidateFileCachePath(filePath)
	return nil
}

type bookmarkSnapshot struct {
	bookmarks   model.Bookmarks
	publicIcons map[string]bool // Absent: unconfigured; false: private references only.
}

func loadBookmarkSnapshot(name string, isFavorite bool) (bookmarkSnapshot, error) {
	var result bookmarkSnapshot
	filePath, err := configPath(name)
	if err != nil {
		return result, err
	}

	exists, err := pathExists(filePath)
	if err != nil {
		return result, fmt.Errorf("stat bookmarks config %s failed: %w", name, err)
	}
	if !exists {
		return result, fmt.Errorf("bookmarks config %s is missing", name)
	}

	return readParsedFileCached(filePath, name, func(raw []byte) (bookmarkSnapshot, error) {
		var snapshot bookmarkSnapshot
		if err := yaml.Unmarshal(raw, &snapshot.bookmarks); err != nil {
			return snapshot, fmt.Errorf("parse bookmarks config %s failed: %w", name, err)
		}
		if err := validateBookmarks(snapshot.bookmarks, isFavorite); err != nil {
			return snapshot, err
		}
		// Index configured URLs only, before any request-derived substitutions.
		icons := make(map[string]bool, len(snapshot.bookmarks.Items))
		for _, item := range snapshot.bookmarks.Items {
			if u, err := url.Parse(strings.TrimSpace(item.URL)); err == nil {
				if src := validation.SiteFaviconURL(u); src != "" {
					icons[src] = icons[src] || !item.Private
				}
			}
			if src := strings.TrimSpace(item.Icon); strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
				icons[src] = icons[src] || !item.Private
			}
		}
		snapshot.publicIcons = icons
		return snapshot, nil
	})
}

func loadBookmarksFromYamlFile(name string, isFavorite bool) (model.Bookmarks, error) {
	snapshot, err := loadBookmarkSnapshot(name, isFavorite)
	if err != nil {
		return model.Bookmarks{}, err
	}
	result := snapshot.bookmarks
	result.Categories = slices.Clone(result.Categories)
	result.Items = slices.Clone(result.Items)
	return result, nil
}

// LoadSiteIconSources shares the immutable file indexes, never the visitor's permissions.
func LoadSiteIconSources(canViewPrivate bool) (func(string) bool, error) {
	apps, err := loadBookmarkSnapshot("apps", true)
	if err != nil {
		return nil, err
	}
	bookmarks, err := loadBookmarkSnapshot("bookmarks", false)
	if err != nil {
		return nil, err
	}
	return func(src string) bool {
		appPublic, app := apps.publicIcons[src]
		bookmarkPublic, bookmark := bookmarks.publicIcons[src]
		return appPublic || bookmarkPublic || canViewPrivate && (app || bookmark)
	}, nil
}

func loadBookmarksFromRaw(raw []byte, isFavorite bool) (model.Bookmarks, error) {
	var result model.Bookmarks
	if err := yaml.Unmarshal(raw, &result); err != nil {
		return result, fmt.Errorf("parse bookmarks raw failed: %w", err)
	}
	if err := validateBookmarks(result, isFavorite); err != nil {
		return result, err
	}
	return result, nil
}

func validateBookmarks(data model.Bookmarks, isFavorite bool) error {
	for index, bookmark := range data.Items {
		if strings.TrimSpace(bookmark.Name) == "" {
			return fmt.Errorf("invalid bookmark at row %d: missing bookmark name", index+1)
		}
		if strings.TrimSpace(bookmark.URL) == "" {
			return fmt.Errorf("invalid bookmark at row %d: missing bookmark link", index+1)
		}
	}

	if isFavorite {
		return nil
	}

	categoryIDs := make(map[string]struct{}, len(data.Categories))
	categoryNames := make(map[string]struct{}, len(data.Categories))
	for index, category := range data.Categories {
		id := strings.TrimSpace(category.ID)
		name := strings.TrimSpace(category.Name)
		if id == "" {
			return fmt.Errorf("invalid bookmark category at row %d: missing category id", index+1)
		}
		if name == "" {
			return fmt.Errorf("invalid bookmark category at row %d: missing category title", index+1)
		}
		if _, exists := categoryIDs[id]; exists {
			return fmt.Errorf("invalid bookmark categories: duplicate category id %q", category.ID)
		}
		if _, exists := categoryNames[name]; exists {
			return fmt.Errorf("invalid bookmark categories: duplicate category title %q", category.Name)
		}
		categoryIDs[id] = struct{}{}
		categoryNames[name] = struct{}{}
	}

	if len(categoryIDs) == 0 {
		for index, bookmark := range data.Items {
			if strings.TrimSpace(bookmark.Category) == "" {
				continue
			}
			return fmt.Errorf("invalid bookmark at row %d: references missing category id %q", index+1, bookmark.Category)
		}
		return nil
	}

	for index, bookmark := range data.Items {
		categoryID := strings.TrimSpace(bookmark.Category)
		if categoryID == "" {
			continue
		}
		if _, exists := categoryIDs[categoryID]; !exists {
			return fmt.Errorf("invalid bookmark at row %d: references unknown category id %q", index+1, bookmark.Category)
		}
	}

	return nil
}

func SaveFavoriteBookmarks(data model.Bookmarks) error {
	return withConfigWriteLock(func() error {
		return saveBookmarksToYamlFile("apps", data, true)
	})
}

func SaveNormalBookmarks(data model.Bookmarks) error {
	return withConfigWriteLock(func() error {
		return saveBookmarksToYamlFile("bookmarks", data, false)
	})
}

func LoadFavoriteBookmarks() (model.Bookmarks, error) {
	return loadBookmarksFromYamlFile("apps", true)
}

func LoadNormalBookmarks() (model.Bookmarks, error) {
	return loadBookmarksFromYamlFile("bookmarks", false)
}

func LoadFavoriteBookmarksFromRaw(raw []byte) (model.Bookmarks, error) {
	return loadBookmarksFromRaw(raw, true)
}

func LoadNormalBookmarksFromRaw(raw []byte) (model.Bookmarks, error) {
	return loadBookmarksFromRaw(raw, false)
}
