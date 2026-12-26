package home

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"html/template"
	mathrand "math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/labstack/echo/v5"

	"github.com/junfuchang/superflare/config/data"
	"github.com/junfuchang/superflare/config/define"
	"github.com/junfuchang/superflare/config/model"
	"github.com/junfuchang/superflare/config/validation"
	"github.com/junfuchang/superflare/internal/auth"
	"github.com/junfuchang/superflare/internal/background"
	"github.com/junfuchang/superflare/internal/fn"
	"github.com/junfuchang/superflare/internal/footer"
	"github.com/junfuchang/superflare/internal/i18n"
	"github.com/junfuchang/superflare/internal/pool"
	"github.com/junfuchang/superflare/internal/resources/templates"
	"github.com/junfuchang/superflare/internal/seo"
	"github.com/junfuchang/superflare/internal/statuspage"
)

const _cspValue = "object-src 'none'; base-uri 'none'; require-trusted-types-for 'script';"
const _cspScriptNone = "script-src 'none'; "
const _inlineClockScript = `(function(){
 const clock = document.getElementById("live-datetime");
 const date = clock.querySelector('[data-role="date"]');
 const day = clock.querySelector('[data-role="day"]');
 const time = clock.querySelector('[data-role="time"]');
 const en = clock.dataset.locale === "en";
 const locale = en ? "en-US" : "zh-CN";
 const dateFormat = new Intl.DateTimeFormat(locale, {year:"numeric", month:en ? "short" : "long", day:en ? "2-digit" : "numeric"});
 const dayFormat = new Intl.DateTimeFormat(locale, {weekday:"long"});
 let lastDate;
 function tick(){
  const now = new Date();
  const today = now.toDateString();
  if (today !== lastDate) {
   date.textContent = dateFormat.format(now);
   day.textContent = dayFormat.format(now);
   lastDate = today;
  }
  time.textContent = now.toTimeString().slice(0,8);
 }
 tick();
 window.setInterval(tick,1000);
}());`
const _inlineBackgroundLoaderScript = background.InlineLoaderScript
const _inlineBookmarkTooltipScript = `(function(){var selector="[data-bookmark-description]";var tooltipId="bookmark-description-tooltip";var tooltip=document.getElementById(tooltipId);if(!tooltip){tooltip=document.createElement("div");tooltip.id=tooltipId;tooltip.className="bookmark-description-tooltip";tooltip.setAttribute("role","tooltip");tooltip.hidden=true;document.body.appendChild(tooltip);}var hoverTarget=null;var hoverReady=false;var hoverTimer=null;var focusTarget=null;var suppressedHoverTarget=null;var suppressedFocusTarget=null;var activeTarget=null;var originalAriaDescribedBy=null;function cancelHoverTimer(){if(hoverTimer!==null){window.clearTimeout(hoverTimer);hoverTimer=null;}}function clearHover(){cancelHoverTimer();hoverTarget=null;hoverReady=false;}function restoreDescription(){if(!activeTarget){return;}if(originalAriaDescribedBy===null){activeTarget.removeAttribute("aria-describedby");}else{activeTarget.setAttribute("aria-describedby",originalAriaDescribedBy);}activeTarget=null;originalAriaDescribedBy=null;}function hideRendered(){restoreDescription();tooltip.hidden=true;tooltip.textContent="";}function position(target){var gap=8;var targetRect=target.getBoundingClientRect();var tooltipRect=tooltip.getBoundingClientRect();var left=targetRect.left+(targetRect.width-tooltipRect.width)/2;var top=targetRect.bottom+gap;if(top+tooltipRect.height>window.innerHeight-gap){top=targetRect.top-tooltipRect.height-gap;}left=Math.max(gap,Math.min(left,window.innerWidth-tooltipRect.width-gap));top=Math.max(gap,Math.min(top,window.innerHeight-tooltipRect.height-gap));tooltip.style.left=Math.round(left)+"px";tooltip.style.top=Math.round(top)+"px";}function show(target){if(!target||!target.isConnected){hideRendered();return;}var description=target.getAttribute("data-bookmark-description");if(!description||!description.trim()){hideRendered();return;}if(activeTarget!==target){restoreDescription();if(!target.isConnected){hideRendered();return;}activeTarget=target;originalAriaDescribedBy=target.getAttribute("aria-describedby");var describedBy=originalAriaDescribedBy?originalAriaDescribedBy.trim().split(/\s+/):[];if(describedBy.indexOf(tooltipId)===-1){describedBy.push(tooltipId);}target.setAttribute("aria-describedby",describedBy.join(" "));}tooltip.textContent=description;tooltip.hidden=false;position(target);}function reconcile(){if(hoverTarget&&!hoverTarget.isConnected){clearHover();}if(focusTarget&&!focusTarget.isConnected){focusTarget=null;}var target=focusTarget||(hoverReady?hoverTarget:null);if(!target){hideRendered();return;}show(target);}function reset(){clearHover();focusTarget=null;hideRendered();}function findTarget(event){var origin=event.target;if(!origin||!origin.closest){return null;}return origin.closest(selector);}function movedWithin(target,relatedTarget){return relatedTarget&&target.contains(relatedTarget);}document.addEventListener("pointerover",function(event){var target=findTarget(event);if(suppressedHoverTarget&&target!==suppressedHoverTarget&&event.target&&event.target.isConnected){suppressedHoverTarget=null;}if(!target||movedWithin(target,event.relatedTarget)){return;}if(target===suppressedHoverTarget){clearHover();reconcile();return;}clearHover();hoverTarget=target;var scheduledTarget=target;hoverTimer=window.setTimeout(function(){hoverTimer=null;if(hoverTarget!==scheduledTarget||!scheduledTarget.isConnected){if(hoverTarget===scheduledTarget){hoverTarget=null;hoverReady=false;}reconcile();return;}hoverReady=true;reconcile();},500);reconcile();});document.addEventListener("pointerout",function(event){var target=findTarget(event);if(!target||movedWithin(target,event.relatedTarget)){return;}if(target===suppressedHoverTarget&&event.relatedTarget&&event.relatedTarget.isConnected){suppressedHoverTarget=null;}if(target===hoverTarget){clearHover();reconcile();}});document.addEventListener("focusin",function(event){var target=findTarget(event);if(suppressedFocusTarget&&target!==suppressedFocusTarget&&event.target&&event.target.isConnected){suppressedFocusTarget=null;}if(target===suppressedFocusTarget){focusTarget=null;reconcile();return;}if(target&&target.isConnected){focusTarget=target;reconcile();}});document.addEventListener("focusout",function(event){var target=findTarget(event);if(!target||movedWithin(target,event.relatedTarget)){return;}if(target===suppressedFocusTarget&&event.relatedTarget&&event.relatedTarget.isConnected){suppressedFocusTarget=null;}if(target===focusTarget){focusTarget=null;reconcile();}});function resetOnActivation(event){var target=findTarget(event);if(!target||(event.type==="auxclick"&&event.button!==1)){return;}suppressedHoverTarget=target;suppressedFocusTarget=target;reset();}document.addEventListener("click",resetOnActivation,true);document.addEventListener("auxclick",resetOnActivation,true);function cleanupDisconnectedTargets(){var changed=false;if(hoverTarget&&!hoverTarget.isConnected){clearHover();changed=true;}if(focusTarget&&!focusTarget.isConnected){focusTarget=null;changed=true;}if(suppressedHoverTarget&&!suppressedHoverTarget.isConnected){suppressedHoverTarget=null;changed=true;}if(suppressedFocusTarget&&!suppressedFocusTarget.isConnected){suppressedFocusTarget=null;changed=true;}if(activeTarget&&!activeTarget.isConnected){changed=true;}if(changed){reconcile();}}var observer=new MutationObserver(cleanupDisconnectedTargets);observer.observe(document.body,{childList:true,subtree:true});window.addEventListener("scroll",reset,true);document.addEventListener("keydown",function(event){if(event.key==="Escape"){reset();}});document.addEventListener("visibilitychange",reset);window.addEventListener("pagehide",reset);}());`
const _inlineHomeDialogScript = `(function(){
var modalSelector=".application-subdirectory-modal,.page-warnings-modal";
var triggerSelector=".application-subdirectory-trigger a[aria-controls],#btn-open-warnings";
var closeSelector=".application-subdirectory-close,.application-subdirectory-backdrop,.page-warnings-close,.page-warnings-backdrop";
var panelSelector='[role="dialog"]';
var inertMarker="data-home-dialog-inert";
var activeModal=null;
var lastTrigger=null;
function triggers(){return Array.prototype.slice.call(document.querySelectorAll(triggerSelector));}
function modalFromHash(){
if(!window.location.hash||window.location.hash==="#"){return null;}
var id=window.location.hash.slice(1);
if(id!=="page-warnings-modal"&&!/^application-subdir-modal-\d+$/.test(id)){return null;}
var candidate=document.getElementById(id);
return candidate&&candidate.matches(modalSelector)?candidate:null;
}
function panelFor(modal){return modal?modal.querySelector(panelSelector):null;}
function findTrigger(modal){
if(!modal){return null;}
var found=null;
triggers().some(function(trigger){
if(trigger.getAttribute("aria-controls")===modal.id){found=trigger;return true;}
return false;
});
return found;
}
function setExpanded(modal){
triggers().forEach(function(trigger){
trigger.setAttribute("aria-expanded",modal&&trigger.getAttribute("aria-controls")===modal.id?"true":"false");
});
}
function setBackgroundInert(modal){
Array.prototype.slice.call(document.body.children).forEach(function(child){
if(child===modal||child.tagName==="SCRIPT"||child.hasAttribute("inert")){return;}
child.setAttribute(inertMarker,"");
child.setAttribute("inert","");
});
}
function restoreBackground(){
Array.prototype.slice.call(document.querySelectorAll("["+inertMarker+"]")).forEach(function(child){
child.removeAttribute("inert");
child.removeAttribute(inertMarker);
});
}
var closing=false;
function syncModal(){
var next=modalFromHash();
if(next===activeModal){return;}
closing=false;
var previous=activeModal;
var trigger=lastTrigger;
var focused=document.activeElement;
if(previous){previous.classList.remove("is-open");}
restoreBackground();
activeModal=next;
lastTrigger=findTrigger(next);
setExpanded(activeModal);
document.body.toggleAttribute("data-home-dialog-open",!!activeModal);
if(activeModal){
activeModal.classList.add("is-open");
setBackgroundInert(activeModal);
var panel=panelFor(activeModal);
if(panel){panel.focus({preventScroll:true});}
}else if(trigger&&trigger.isConnected&&(focused===document.body||previous.contains(focused))){
trigger.focus({preventScroll:true});
}
}
function closeActiveModal(){
if(!activeModal||closing){return;}
if(window.history.state&&window.history.state.superflareHomeDialog===activeModal.id){
closing=true;
window.history.back();
return;
}
var pageURL=new URL(window.location.href);
pageURL.hash="";
window.history.replaceState(window.history.state,"",pageURL.href);
syncModal();
}
function focusableElements(modal){
var panel=panelFor(modal);
if(!panel){return [];}
return Array.prototype.slice.call(panel.querySelectorAll('a[href],summary,button:not([disabled]),input:not([disabled]),select:not([disabled]),textarea:not([disabled]),[tabindex]:not([tabindex="-1"])')).filter(function(node){
return node.getClientRects().length>0&&!node.hasAttribute("disabled");
});
}
document.addEventListener("click",function(event){
var origin=event.target;
if(event.defaultPrevented||event.button!==0||event.metaKey||event.ctrlKey||event.shiftKey||event.altKey||!origin||!origin.closest){return;}
var closeControl=origin.closest(closeSelector);
if(closeControl&&activeModal&&activeModal.contains(closeControl)){event.preventDefault();closeActiveModal();return;}
var trigger=origin.closest(triggerSelector);
if(!trigger){return;}
var modal=document.getElementById(trigger.getAttribute("aria-controls"));
if(!modal||!modal.matches(modalSelector)||modal===activeModal){return;}
event.preventDefault();
window.history.pushState({superflareHomeDialog:modal.id},"","#"+modal.id);
syncModal();
});
document.addEventListener("keydown",function(event){
if(!activeModal||event.defaultPrevented||event.isComposing){return;}
if(event.key==="Escape"){event.preventDefault();closeActiveModal();return;}
if(event.key!=="Tab"){return;}
var panel=panelFor(activeModal);
if(!panel){return;}
var items=focusableElements(activeModal);
if(!items.length){event.preventDefault();panel.focus({preventScroll:true});return;}
var first=items[0];
var last=items[items.length-1];
var focused=document.activeElement;
if(event.shiftKey){
if(focused===first||focused===panel||!activeModal.contains(focused)){event.preventDefault();last.focus();}
}else if(focused===last||!activeModal.contains(focused)){event.preventDefault();first.focus();}
});
document.body.setAttribute("data-home-dialog-ready","");
window.addEventListener("popstate",syncModal);
window.addEventListener("hashchange",syncModal);
syncModal();
}());`

var cryptoRandRead = rand.Read

func setCSPHeader(c *echo.Context, scriptNonce string, customScripts bool) {
	if define.CurrentAppRuntimeFlags().DisableCSP {
		return
	}
	policy := getCSPValue(scriptNonce)
	if customScripts {
		// Trust nonce-authorized analytics loaders that create child scripts.
		policy = "script-src 'nonce-" + scriptNonce + "' 'strict-dynamic'; object-src 'none'; base-uri 'none';"
	}
	c.Response().Header().Set("Content-Security-Policy", policy)
}

func backgroundOpacity(options model.Application) float64 {
	return float64(min(max(options.BackgroundOpacity, 0), 100)) / 100
}

func customHomeStyle(options model.Application, assets background.Assets) template.HTML {
	var b strings.Builder
	if assets.Enabled {
		opacity := strconv.FormatFloat(backgroundOpacity(options), 'f', 2, 64)
		blur := max(options.BackgroundBlur, 0)
		b.WriteString(`<style>.page-background{position:fixed;inset:0;z-index:-1;pointer-events:none;overflow:hidden;}.page-background img{position:absolute;inset:0;width:100%;height:100%;object-fit:cover;object-position:center center;transform:scale(1.08);filter:blur(`)
		b.WriteString(strconv.Itoa(blur))
		b.WriteString(`px);opacity:`)
		b.WriteString(opacity)
		b.WriteString(`;}body.has-preview-background,body.has-loaded-background{background-image:none !important;}.page-background-preview{opacity:0;}.page-background.has-preview .page-background-preview{opacity:`)
		b.WriteString(opacity)
		b.WriteString(`;}.page-background-full{opacity:0;}.page-background.is-loaded .page-background-preview{opacity:0;}.page-background.is-loaded .page-background-full{opacity:`)
		b.WriteString(opacity)
		b.WriteString(`;}.page-background.is-failed .page-background-full{opacity:0;}</style>`)
		if assets.AccentColor != "" {
			b.WriteString(`<style>body{--scrollbar-accent:`)
			b.WriteString(assets.AccentColor)
			b.WriteString(`;}</style>`)
		}
	}
	if options.HomeMaxWidth > 0 {
		b.WriteString(`<style>#page-home.pageview .container{max-width:`)
		b.WriteString(strconv.Itoa(options.HomeMaxWidth))
		b.WriteString(`px;}</style>`)
	}
	if options.HomeMaxColumns > 0 {
		b.WriteString(`<style>body{--home-columns:`)
		b.WriteString(strconv.Itoa(options.HomeMaxColumns))
		b.WriteString(`;}</style>`)
	}
	if options.GlassEffect != "" && options.GlassEffect != "none" && options.GlassIntensity > 0 {
		intensity := min(options.GlassIntensity, 100)
		blur := 6 + intensity/4
		tintAlpha := 0.06 + float64(intensity)/520
		highlightAlpha := 0.12 + float64(intensity)/480
		if !assets.Enabled {
			b.WriteString(`<style>body.glass-frosted,body.glass-liquid{background-image:radial-gradient(circle at top,rgba(255,255,255,`)
			b.WriteString(strconv.FormatFloat(tintAlpha, 'f', 3, 64))
			b.WriteString(`),transparent 58%),linear-gradient(180deg,rgba(255,255,255,`)
			b.WriteString(strconv.FormatFloat(tintAlpha/1.2, 'f', 3, 64))
			b.WriteString(`),transparent 72%);}</style>`)
		} else {
			b.WriteString(`<style>.page-background::after{content:"";position:absolute;inset:0;background:linear-gradient(180deg,rgba(255,255,255,`)
			b.WriteString(strconv.FormatFloat(tintAlpha, 'f', 3, 64))
			b.WriteString(`),rgba(255,255,255,`)
			b.WriteString(strconv.FormatFloat(tintAlpha/1.6, 'f', 3, 64))
			b.WriteString(`));backdrop-filter:blur(`)
			b.WriteString(strconv.Itoa(blur))
			b.WriteString(`px);-webkit-backdrop-filter:blur(`)
			b.WriteString(strconv.Itoa(blur))
			b.WriteString(`px);}body.glass-liquid .page-background::after{background:radial-gradient(circle at top left,rgba(255,255,255,`)
			b.WriteString(strconv.FormatFloat(highlightAlpha, 'f', 3, 64))
			b.WriteString(`),transparent 38%),linear-gradient(180deg,rgba(255,255,255,`)
			b.WriteString(strconv.FormatFloat(tintAlpha, 'f', 3, 64))
			b.WriteString(`),rgba(255,255,255,`)
			b.WriteString(strconv.FormatFloat(tintAlpha/1.8, 'f', 3, 64))
			b.WriteString(`));box-shadow:inset 0 1px 0 rgba(255,255,255,.22),inset 0 -40px 80px rgba(255,255,255,.04);}</style>`)
		}
	}
	if options.BookmarkCategoryColor != "" || options.BookmarkItemColor != "" {
		b.WriteString(`<style>`)
		if options.BookmarkCategoryColor != "" {
			b.WriteString(`.bookmark-module .bookmark-group-container h3.bookmark-group-title,.bookmark-module .bookmark-subdir summary,.bookmark-module .bookmark-subdir summary::before{color:`)
			b.WriteString(options.BookmarkCategoryColor)
			b.WriteString(`;}`)
		}
		if options.BookmarkItemColor != "" {
			b.WriteString(`.bookmark-module .bookmark-group-container .bookmark-list a.bookmark,.bookmark-module .bookmark-group-container .bookmark-list a.bookmark span{color:`)
			b.WriteString(options.BookmarkItemColor)
			b.WriteString(`;}.bookmark-module .bookmark-group-container .bookmark-list a.bookmark img{color:`)
			b.WriteString(options.BookmarkItemColor)
			b.WriteString(`;}`)
		}
		b.WriteString(`</style>`)
	}
	return template.HTML(b.String())
}

func renderBackgroundHTML(assets background.Assets) template.HTML {
	if !assets.Enabled {
		return ""
	}

	previewSource := strings.TrimSpace(background.PreviewSource(assets))
	fullSource := template.HTMLEscapeString(assets.FullURL)
	var b strings.Builder
	b.WriteString(`<div class="page-background" aria-hidden="true">`)
	if previewSource != "" {
		b.WriteString(`<img class="page-background-preview" src="`)
		b.WriteString(template.HTMLEscapeString(previewSource))
		b.WriteString(`" alt="" loading="eager" fetchpriority="high" decoding="async">`)
	}
	b.WriteString(`<img class="page-background-full" src="`)
	b.WriteString(fullSource)
	b.WriteString(`" alt="" loading="eager" fetchpriority="high" decoding="async"></div>`)
	return template.HTML(b.String())
}

func cssURLValue(input string) string {
	input = strings.ReplaceAll(input, `\`, `\\`)
	input = strings.ReplaceAll(input, `'`, `\'`)
	input = strings.ReplaceAll(input, "\n", "")
	input = strings.ReplaceAll(input, "\r", "")
	return input
}

func pageAppearance(options model.Application, assets background.Assets) (template.CSS, string, error) {
	baseStyle, styleWarning, err := statuspage.RequireConfiguredBodyStyleForRender(options.Locale, "home")
	if err != nil {
		return "", "", err
	}
	base := string(baseStyle)
	previewSource := strings.TrimSpace(background.PreviewSource(assets))
	if previewSource == "" {
		return template.CSS(base), styleWarning, nil
	}
	var b strings.Builder
	b.WriteString(base)
	if overlayAlpha := 1 - backgroundOpacity(options); overlayAlpha > 0 {
		overlay := rgbaOverlay(extractBodyBackgroundColor(base), overlayAlpha)
		b.WriteString(`background-image:linear-gradient(`)
		b.WriteString(overlay)
		b.WriteString(`,`)
		b.WriteString(overlay)
		b.WriteString(`),url('`)
	} else {
		b.WriteString(`background-image:url('`)
	}
	b.WriteString(cssURLValue(previewSource))
	b.WriteString(`');background-position:center center;background-repeat:no-repeat;background-size:cover;`)
	return template.CSS(b.String()), styleWarning, nil
}

func extractBodyBackgroundColor(base string) string {
	_, rest, _ := strings.Cut(base, "--color-background:")
	color, _, _ := strings.Cut(rest, ";")
	return strings.TrimSpace(color)
}

func rgbaOverlay(color string, alpha float64) string {
	alpha = min(max(alpha, 0), 1)
	color = strings.TrimSpace(color)
	if strings.HasPrefix(color, "#") {
		if r, g, b, ok := hexToRGB(color); ok {
			return fmt.Sprintf("rgba(%d,%d,%d,%.3f)", r, g, b, alpha)
		}
	}
	if strings.HasPrefix(strings.ToLower(color), "rgb(") {
		parts := strings.TrimSuffix(strings.TrimPrefix(color, "rgb("), ")")
		return "rgba(" + parts + "," + strconv.FormatFloat(alpha, 'f', 3, 64) + ")"
	}
	if strings.HasPrefix(strings.ToLower(color), "rgba(") {
		parts := strings.TrimSuffix(strings.TrimPrefix(color, "rgba("), ")")
		items := strings.Split(parts, ",")
		if len(items) >= 3 {
			return "rgba(" + strings.TrimSpace(items[0]) + "," + strings.TrimSpace(items[1]) + "," + strings.TrimSpace(items[2]) + "," + strconv.FormatFloat(alpha, 'f', 3, 64) + ")"
		}
	}
	return fmt.Sprintf("rgba(26,26,26,%.3f)", alpha)
}

func hexToRGB(color string) (int, int, int, bool) {
	hex := strings.TrimPrefix(strings.TrimSpace(color), "#")
	switch len(hex) {
	case 3:
		r, errR := strconv.ParseUint(strings.Repeat(string(hex[0]), 2), 16, 8)
		g, errG := strconv.ParseUint(strings.Repeat(string(hex[1]), 2), 16, 8)
		b, errB := strconv.ParseUint(strings.Repeat(string(hex[2]), 2), 16, 8)
		return int(r), int(g), int(b), errR == nil && errG == nil && errB == nil
	case 6, 8:
		r, errR := strconv.ParseUint(hex[0:2], 16, 8)
		g, errG := strconv.ParseUint(hex[2:4], 16, 8)
		b, errB := strconv.ParseUint(hex[4:6], 16, 8)
		return int(r), int(g), int(b), errR == nil && errG == nil && errB == nil
	default:
		return 0, 0, 0, false
	}
}

func RegisterRouting(e *echo.Echo) {
	e.GET(define.RegularPages.Home.Path, pageHome)
	e.POST(define.RegularPages.Home.Path, pageSearch)
	e.GET(define.RegularPages.Help.Path, renderHelp)
	if !strings.EqualFold(strings.TrimSpace(define.CurrentAppRuntimeFlags().Visibility), "PRIVATE") {
		e.GET(define.RegularPages.Applications.Path, pageApplication)
		e.GET(define.RegularPages.Bookmarks.Path, pageBookmark)
	} else {
		e.GET(define.RegularPages.Applications.Path, pageApplication, auth.AuthRequired)
		e.GET(define.RegularPages.Bookmarks.Path, pageBookmark, auth.AuthRequired)
	}
}

func pageHome(c *echo.Context) error {
	return renderPage(c, seo.PageHome, "")
}

func canViewPrivateItems(c *echo.Context) bool {
	if auth.IsLoginDisabled(c) {
		return true
	}
	return auth.ResolveLoginDisplayStateForView(c).ShowLoginInfo
}

func resolveHomeAssets(options model.Application) (background.Assets, error) {
	source := strings.TrimSpace(options.BackgroundImage)
	if source == "" {
		return background.Assets{}, nil
	}
	if strings.EqualFold(strings.TrimSpace(options.BackgroundImageMode), "upload") || strings.HasPrefix(source, "/user-assets/") {
		if err := background.CheckUploadedBackground(); err != nil {
			return background.Assets{}, fmt.Errorf("resolve uploaded background asset failed: %w", err)
		}
	}
	return background.ResolveAssets(options), nil
}

func renderHelp(c *echo.Context) error {
	return renderPage(c, seo.PageHelp, "")
}

func pageBookmark(c *echo.Context) error {
	return renderPage(c, seo.PageBookmarks, "")
}

func pageApplication(c *echo.Context) error {
	return renderPage(c, seo.PageApplications, "")
}

func pageSearch(c *echo.Context) error {
	form, err := readSearchForm(c)
	if err != nil {
		return pageError(c, echo.StatusCode(err), err.Error())
	}
	return renderPage(c, seo.PageHome, strings.TrimSpace(form.Get("search")))
}

func pageError(c *echo.Context, status int, message string) error {
	return statuspage.HTML(c, status, statuspage.BuildHTTPErrorPage(statuspage.CurrentLocale(c), status, message))
}

func renderPage(c *echo.Context, kind seo.PageKind, filter string) error {
	options, err := data.GetAllSettingsOptions()
	if err != nil {
		statuspage.BindOptionsLoadError(c, err)
		return pageError(c, http.StatusInternalServerError, err.Error())
	}
	statuspage.BindOptions(c, options)
	options, warnings := statuspage.PrepareHomeOptionsForRender(options)
	locale := options.Locale
	subPage := kind == seo.PageBookmarks || kind == seo.PageApplications
	if kind == seo.PageHome {
		if utf8.RuneCountInString(filter) > searchQueryMaxRunes {
			return pageError(c, http.StatusBadRequest, "search query too long")
		}
		if shouldUseExternalSearch(options) {
			if filter != "" {
				if target, err := buildSearchEngineURL(options, filter); err == nil {
					return c.Redirect(http.StatusFound, target)
				}
			}
			if _, err := buildSearchEngineURL(options, "example"); err != nil {
				options.SearchMode = "bookmarks"
				warnings = append(warnings, i18n.T(locale, "search_engine_custom_template_fallback"))
			}
		}
	}

	assets, warnings := resolveHomeAssetsForRender(options, warnings)
	pageStyle, styleWarning, err := pageAppearance(options, assets)
	if err != nil {
		return pageError(c, http.StatusInternalServerError, err.Error())
	}
	if styleWarning != "" {
		warnings = append(warnings, styleWarning)
	}

	options.ShowApps = kind == seo.PageHelp || options.ShowApps && (kind == seo.PageHome || kind == seo.PageApplications)
	options.ShowBookmarks = options.ShowBookmarks && (kind == seo.PageHome || kind == seo.PageBookmarks)
	options.ShowFavorites = options.ShowFavorites && kind == seo.PageHome
	apps, bookmarks, err := loadPageContent(c, &options, kind, filter)
	if err != nil {
		return pageError(c, http.StatusInternalServerError, err.Error())
	}
	warnings = appendConfiguredIconWarnings(locale, options.IconMode, apps.items, bookmarks.items, warnings)

	hasNetworkLinks := hasLocalNetworkLinks(apps.items, bookmarks.items)
	hasDialog := homeDialogsEnabled(options, warnings, apps.HasDirectories)
	showClock := !subPage && options.ShowDateTime
	customScripts := hasCustomScripts(options)
	iconScript := inlineSiteIconRefreshScript(options)
	needsScript := showClock || assets.Enabled || iconScript != "" || hasNetworkLinks || bookmarks.HasDescriptions || hasDialog || customScripts
	scriptNonce, err := maybeMakeScriptNonce(needsScript)
	if err != nil {
		return pageError(c, http.StatusInternalServerError, err.Error())
	}
	setCSPHeader(c, scriptNonce, customScripts)

	m := pool.GetTemplateMap()
	defer pool.PutTemplateMap(m)
	m["Locale"] = locale
	m["DebugMode"] = define.CurrentAppRuntimeFlags().DebugMode
	m["PageInlineStyle"] = define.GetPageInlineStyle()
	m["PageAppearance"] = pageStyle
	input := seo.PageOptions(options, c.Request(), kind)
	m["SubPage"] = subPage
	if subPage {
		m["PageName"] = input.Name
	} else {
		bindHeroAndSearch(m, options, kind, filter)
	}
	bindPageContent(m, &options, filter, apps, bookmarks)
	m["OptionTitle"] = options.Title
	m["OptionSiteIcon"] = options.SiteIcon
	footer.BindTemplateData(m, options.Footer)
	m["OptionHideSettingsButton"] = options.HideSettingsButton
	m["OptionHideHelpButton"] = options.HideHelpButton
	m["OptionHideWarningsButton"] = options.HideWarningsButton
	m["BodyClassName"] = template.HTMLAttr(getBodyClassName(options))
	m["HasBackgroundAssets"] = assets.Enabled
	m["BackgroundHTML"] = renderBackgroundHTML(assets)
	m["CustomHomeStyle"] = customHomeStyle(options, assets)
	m["RenderWarnings"] = warnings
	m["HasRenderWarnings"] = len(warnings) > 0
	m["ScriptNonce"] = scriptNonce
	m["CustomScripts"] = renderCustomScripts(options.CustomScripts, scriptNonce)
	m["InlineHomeDialogScript"] = inlineHomeDialogScript(hasDialog)
	m["InlineBackgroundLoaderScript"] = template.JS(_inlineBackgroundLoaderScript)
	m["InlineSiteIconRefreshScript"] = iconScript
	m["InlineBookmarkTooltipScript"] = inlineBookmarkTooltipScript(bookmarks.HasDescriptions)
	bindLocalNetwork(m, options, c.Request(), hasNetworkLinks)
	input.NoIndex = filter != ""
	input.Items = seoLinks(kind, apps.items, bookmarks.items)
	seo.BuildTemplateData(m, input)
	return templates.Render(c, http.StatusOK, "home.html", m)
}

func loadPageContent(c *echo.Context, options *model.Application, kind seo.PageKind, filter string) (applicationProjection, bookmarkModules, error) {
	var apps applicationProjection
	if kind == seo.PageHelp {
		apps.HTML = GenerateHelpTemplate(options.Locale)
		return apps, bookmarkModules{}, nil
	}
	if !options.ShowApps && !options.ShowBookmarks && !options.ShowFavorites {
		return apps, bookmarkModules{}, nil
	}
	requestURL := fn.ParseRequestURLTo(c.Request())
	canViewPrivate := canViewPrivateItems(c)
	if options.ShowApps {
		var err error
		apps, err = generateApplications(filter, options, &requestURL, canViewPrivate)
		if err != nil {
			return apps, bookmarkModules{}, err
		}
	}
	bookmarks, err := generateBookmarkModules(filter, options, &requestURL, canViewPrivate)
	return apps, bookmarks, err
}

func bindPageContent(m map[string]any, options *model.Application, filter string, apps applicationProjection, bookmarks bookmarkModules) {
	locale := options.Locale
	m["BookmarksURI"] = define.RegularPages.Bookmarks.Path
	m["ApplicationsURI"] = define.RegularPages.Applications.Path
	m["SettingsURI"] = define.RegularPages.Settings.Path
	m["AppsTitle"] = sectionTitle(options.AppsTitle, locale, "apps")
	m["FavoritesTitle"] = sectionTitle(strings.TrimSpace(options.FavoritesTitle), locale, "favorites")
	m["BookmarksTitle"] = sectionTitle(options.BookmarksTitle, locale, "bookmarks")
	m["Applications"] = apps.HTML
	m["ApplicationSubdirectoryModals"] = apps.Modals
	m["HasApplicationSubdirectories"] = apps.HasDirectories
	m["Bookmarks"] = bookmarks.Bookmarks
	m["Favorites"] = bookmarks.Favorites
	m["OptionShowApps"] = options.ShowApps && (filter == "" || len(apps.items) > 0)
	m["OptionShowFavorites"] = bookmarks.Favorites != ""
	m["OptionShowBookmarks"] = options.ShowBookmarks && (filter == "" || len(bookmarks.items) > 0)
	m["HasKeyword"] = filter != ""
	if filter != "" {
		m["SearchResultLabel"] = i18n.Tf(locale, "search_result", filter)
		m["SearchNoResults"] = len(apps.items) == 0 && len(bookmarks.items) == 0
	}
}

func bindHeroAndSearch(m map[string]any, options model.Application, kind seo.PageKind, filter string) {
	locale := options.Locale
	m["OptionShowDateTime"] = options.ShowDateTime
	if options.ShowDateTime {
		now := time.Now()
		m["HeroDate"] = now.Format(i18n.DateFormat(locale))
		m["HeroTime"] = now.Format("15:04:05")
		m["HeroDay"] = i18n.Weekday(locale, now.Weekday())
		m["InlineClockScript"] = template.JS(_inlineClockScript)
	}
	m["OptionShowTitle"] = options.ShowTitle
	if kind == seo.PageHelp {
		m["Greetings"] = i18n.T(locale, "page_help")
	} else {
		m["Greetings"] = getGreeting(options.Greetings, locale)
	}
	m["ShowSearchComponent"] = options.ShowSearchComponent
	m["DisabledSearchAutoFocus"] = kind == seo.PageHelp || options.DisabledSearchAutoFocus
	m["SearchKeyword"] = buildSearchPlaceholder(options, locale)
	m["SearchHintLabel"] = buildSearchHintLabel(options, locale)
	m["SearchMaxLength"] = searchQueryMaxRunes
	m["SearchValue"] = filter
	if shouldUseExternalSearch(options) && strings.EqualFold(strings.TrimSpace(options.SearchEngineOpenMode), "new-tab") {
		m["SearchFormTarget"] = "_blank"
		m["SearchFormRel"] = "noopener noreferrer"
	}
}

func getGreeting(greeting, locale string) string {
	defaultWord := i18n.T(locale, "greetings_placeholder")
	words := splitGreetingOptions(greeting)
	count := len(words)
	if count == 0 {
		return defaultWord
	}
	if count == 1 {
		return words[0]
	}
	if count != 4 {
		return words[mathrand.Intn(count)] //#nosec G404 -- non-crypto randomness is sufficient for rotating greetings
	}
	hour, _, _ := time.Now().Clock()
	if hour >= 5 && hour <= 10 {
		return words[0]
	}
	if hour >= 11 && hour <= 13 {
		return words[1]
	}
	if hour >= 14 && hour <= 18 {
		return words[2]
	}
	return words[3]
}

func splitGreetingOptions(greeting string) []string {
	parts := strings.Split(greeting, ";")
	result := make([]string, 0, len(parts))
	for _, item := range parts {
		item = strings.TrimSpace(item)
		if item != "" {
			result = append(result, item)
		}
	}
	return result
}

func shouldUseExternalSearch(options model.Application) bool {
	return strings.EqualFold(strings.TrimSpace(options.SearchMode), "engine")
}

// The home page considers the first 60 displayed items across both sections.
// Dedicated pages include up to 60 public items, skipping private entries.
func seoLinks(kind seo.PageKind, apps, bookmarks []model.Bookmark) []seo.Link {
	const limit = 60
	links := make([]seo.Link, 0, min(len(apps)+len(bookmarks), limit))
	remaining := limit
	for _, group := range [][]model.Bookmark{apps, bookmarks} {
		for _, item := range group {
			if remaining == 0 {
				return links
			}
			if !item.Private {
				links = append(links, seo.Link{Name: item.Name, URL: item.URL, Description: item.Desc})
			}
			if kind == seo.PageHome || !item.Private {
				remaining--
			}
		}
	}
	return links
}

func buildSearchPlaceholder(options model.Application, locale string) string {
	if !shouldUseExternalSearch(options) {
		return i18n.T(locale, "search_placeholder")
	}
	return i18n.Tf(locale, "search_engine_placeholder", searchEngineDisplayName(options, locale))
}

func buildSearchHintLabel(options model.Application, locale string) string {
	if !shouldUseExternalSearch(options) {
		return i18n.T(locale, "search_label")
	}
	return i18n.Tf(locale, searchEngineLabelKey(options), searchEngineDisplayName(options, locale))
}

func searchEngineDisplayName(options model.Application, locale string) string {
	switch strings.ToLower(strings.TrimSpace(options.SearchEngine)) {
	case "baidu":
		return "Baidu"
	case "bing":
		return "Bing"
	case "google":
		return "Google"
	case "duckduckgo":
		return "DuckDuckGo"
	case "custom":
		return i18n.T(locale, "search_engine_custom")
	default:
		return "Bing"
	}
}

func buildSearchEngineURL(options model.Application, keyword string) (string, error) {
	return validation.BuildSearchURL(searchEngineTemplate(options), keyword)
}

func searchEngineTemplate(options model.Application) string {
	switch strings.ToLower(strings.TrimSpace(options.SearchEngine)) {
	case "baidu":
		return "https://www.baidu.com/s?wd=%s"
	case "bing":
		return "https://www.bing.com/search?q=%s"
	case "google":
		return "https://www.google.com/search?q=%s"
	case "duckduckgo":
		return "https://duckduckgo.com/?q=%s"
	case "custom":
		return strings.TrimSpace(options.SearchEngineCustomTemplate)
	default:
		return "https://www.bing.com/search?q=%s"
	}
}

func searchEngineLabelKey(options model.Application) string {
	if strings.EqualFold(strings.TrimSpace(options.SearchEngineOpenMode), "new-tab") {
		return "search_engine_label_new_tab"
	}
	return "search_engine_label"
}

func getBodyClassName(options model.Application) string {
	bodyClassName := ""
	if !options.KeepLetterCase {
		bodyClassName += "app-content-uppercase "
	}
	if options.GlassEffect == "frosted" || options.GlassEffect == "liquid" {
		bodyClassName += "glass-" + options.GlassEffect + " "
	}
	return bodyClassName
}

func sectionTitle(title, locale, key string) string {
	if strings.TrimSpace(title) != "" {
		return title
	}
	return i18n.T(locale, key)
}

func getCSPValue(scriptNonce string) string {
	if scriptNonce == "" {
		return _cspScriptNone + _cspValue
	}
	return "script-src 'nonce-" + scriptNonce + "'; " + _cspValue
}

func maybeMakeScriptNonce(enabled bool) (string, error) {
	if !enabled {
		return "", nil
	}
	buf := make([]byte, 16)
	if _, err := cryptoRandRead(buf); err != nil {
		return "", fmt.Errorf("generate script nonce failed: %w", err)
	}
	return base64.RawStdEncoding.EncodeToString(buf), nil
}

func inlineSiteIconRefreshScript(options model.Application) template.JS {
	if !hasAsyncSiteIconRefresh(options) {
		return ""
	}
	return template.JS(_inlineSiteIconRefreshScript)
}

func inlineBookmarkTooltipScript(enabled bool) template.JS {
	if !enabled {
		return ""
	}
	return template.JS(_inlineBookmarkTooltipScript)
}

func homeDialogsEnabled(options model.Application, warnings []string, hasDirectories bool) bool {
	return hasDirectories || (!options.HideWarningsButton && len(warnings) > 0)
}

func inlineHomeDialogScript(enabled bool) template.JS {
	if !enabled {
		return ""
	}
	return template.JS(_inlineHomeDialogScript)
}

func hasAsyncSiteIconRefresh(options model.Application) bool {
	return strings.ToUpper(strings.TrimSpace(options.IconMode)) != define.IconModeHidden
}
