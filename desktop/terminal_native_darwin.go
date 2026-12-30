//go:build darwin && !purego

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>
#include <libproc.h>
#include <stdlib.h>
#include <string.h>

static NSString *cssColor(NSColor *color) {
	NSColor *c = [color colorUsingColorSpace:[NSColorSpace sRGBColorSpace]];
	if (!c) return nil;
	int parts[3] = {
		(int)lround(fmin(fmax(c.redComponent, 0), 1) * 255),
		(int)lround(fmin(fmax(c.greenComponent, 0), 1) * 255),
		(int)lround(fmin(fmax(c.blueComponent, 0), 1) * 255),
	};
	return [NSString stringWithFormat:@"#%02x%02x%02x", parts[0], parts[1], parts[2]];
}

static double number(NSDictionary *d, NSString *key, double fallback) {
	id v = d[key];
	return [v isKindOfClass:[NSNumber class]] ? [v doubleValue] : fallback;
}

static NSString *string(NSDictionary *d, NSString *key) {
	id v = d[key];
	return [v isKindOfClass:[NSString class]] ? v : @"";
}

static void putFont(NSMutableDictionary *look, NSString *name, double size, NSFont *font) {
	if (!font && name.length) font = [NSFont fontWithName:name size:size > 0 ? size : 12];
	NSString *family = font.familyName ?: name;
	if ([family hasPrefix:@"."] || [name hasPrefix:@"."] || [name hasPrefix:@"SFMono"]) family = @"ui-monospace";
	look[@"font"] = family ?: @"";
	look[@"fontSize"] = @(size);
	int weights[] = {100, 100, 200, 300, 300, 400, 500, 500, 600, 700, 800, 900};
	NSInteger w = font ? [[NSFontManager sharedFontManager] weightOfFont:font] : 5;
	look[@"fontWeight"] = @(weights[MAX(0, MIN(w, 11))]);
}

static NSString *itermColor(NSDictionary *p, NSString *name, NSString *mode) {
	NSDictionary *c = p[[name stringByAppendingString:mode]] ?: p[name];
	if (![c isKindOfClass:[NSDictionary class]]) return nil;
	double r = number(c, @"Red Component", 0), g = number(c, @"Green Component", 0), b = number(c, @"Blue Component", 0);
	NSColor *color = [string(c, @"Color Space") isEqualToString:@"P3"]
		? [NSColor colorWithDisplayP3Red:r green:g blue:b alpha:1]
		: [NSColor colorWithSRGBRed:r green:g blue:b alpha:1];
	return cssColor(color);
}

static NSDictionary *itermColors(NSDictionary *p, NSString *mode) {
	NSMutableDictionary *out = [NSMutableDictionary dictionary];
	NSDictionary *names = @{
		@"background": @"Background Color", @"foreground": @"Foreground Color", @"cursor": @"Cursor Color",
		@"cursorText": @"Cursor Text Color", @"selection": @"Selection Color", @"selectionText": @"Selected Text Color",
	};
	for (NSString *key in names) out[key] = itermColor(p, names[key], mode) ?: @"";
	NSMutableArray *ansi = [NSMutableArray array];
	for (int i = 0; i < 16; i++) {
		NSString *c = itermColor(p, [NSString stringWithFormat:@"Ansi %d Color", i], mode);
		if (c) [ansi addObject:c];
	}
	out[@"ansi"] = ansi.count == 16 ? ansi : @[];
	return out;
}

static NSArray *itermLooks(NSDictionary *prefs) {
	NSMutableArray *out = [NSMutableArray array];
	NSArray *profiles = prefs[@"New Bookmarks"];
	if (![profiles isKindOfClass:[NSArray class]]) return out;
	for (NSDictionary *p in profiles) {
		if (![p isKindOfClass:[NSDictionary class]]) continue;
		NSMutableDictionary *look = [NSMutableDictionary dictionary];
		NSString *guid = string(p, @"Guid");
		look[@"id"] = [@"iterm:" stringByAppendingString:guid];
		look[@"app"] = @"iTerm";
		look[@"profile"] = string(p, @"Name");
		look[@"isDefault"] = @((BOOL)(guid.length && [guid isEqualToString:string(prefs, @"Default Bookmark Guid")]));
		BOOL modes = [p[@"Use Separate Colors for Light and Dark Mode"] boolValue];
		look[@"light"] = itermColors(p, modes ? @" (Light)" : @"");
		look[@"dark"] = itermColors(p, modes ? @" (Dark)" : @"");

		NSString *font = string(p, @"Normal Font");
		NSRange space = [font rangeOfString:@" " options:NSBackwardsSearch];
		if (space.location != NSNotFound) {
			putFont(look, [font substringToIndex:space.location], [[font substringFromIndex:space.location + 1] doubleValue], nil);
		}
		look[@"lineHeight"] = @(number(p, @"Vertical Spacing", 1));
		look[@"letterSpacing"] = @(number(p, @"Horizontal Spacing", 1));
		NSArray *cursors = @[@"underline", @"bar", @"block"];
		look[@"cursor"] = cursors[(NSUInteger)MAX(0, MIN(number(p, @"Cursor Type", 2), 2))];
		look[@"blink"] = @([p[@"Blinking Cursor"] boolValue]);
		look[@"scrollback"] = @([p[@"Unlimited Scrollback"] boolValue] ? 100000 : (int)number(p, @"Scrollback Lines", 1000));
		look[@"optionIsMeta"] = @((BOOL)(number(p, @"Option Key Sends", 0) != 0));
		look[@"brightBold"] = @([p[@"Use Bright Bold"] boolValue]);

		NSMutableArray *skipped = [NSMutableArray array];
		if (string(p, @"Background Image Location").length) [skipped addObject:@"background image"];
		if (number(p, @"Transparency", 0) > 0) [skipped addObject:@"see-through background"];
		if ([p[@"Use Non-ASCII Font"] boolValue]) [skipped addObject:@"second font for other characters"];
		if ([p[@"ASCII Ligatures"] boolValue]) [skipped addObject:@"ligatures"];
		if ([string(p, @"Custom Command") length] && ![string(p, @"Custom Command") isEqualToString:@"No"]) [skipped addObject:@"start command"];
		if ([p[@"Triggers"] isKindOfClass:[NSArray class]] && [p[@"Triggers"] count]) [skipped addObject:@"triggers"];
		look[@"skipped"] = skipped;
		[out addObject:look];
	}
	return out;
}

static id unarchive(NSDictionary *p, NSString *key, Class type) {
	NSData *data = p[key];
	if (![data isKindOfClass:[NSData class]]) return nil;
	return [NSKeyedUnarchiver unarchivedObjectOfClass:type fromData:data error:nil];
}

static NSDictionary *appleColors(NSDictionary *p, BOOL dark) {
	NSColor *(^color)(NSString *) = ^NSColor *(NSString *key) { return unarchive(p, key, [NSColor class]); };
	NSMutableDictionary *out = [NSMutableDictionary dictionary];
	NSString *background = cssColor(color(@"BackgroundColor")), *text = cssColor(color(@"TextColor"));
	if (!background && !text) dark ? (background = @"#1e1e1e", text = @"#ffffff") : (background = @"#ffffff", text = @"#000000");
	out[@"background"] = background ?: @"#ffffff";
	out[@"foreground"] = text ?: @"#000000";
	out[@"cursor"] = cssColor(color(@"CursorColor")) ?: @"#8e8e8e";
	out[@"cursorText"] = @"";
	out[@"selection"] = cssColor(color(@"SelectionColor")) ?: (dark ? @"#3f638b" : @"#b3d7ff");
	out[@"selectionText"] = @"";
	NSArray *names = @[@"Black", @"Red", @"Green", @"Yellow", @"Blue", @"Magenta", @"Cyan", @"White"];
	NSArray *defaults = @[
		@"#000000", @"#990000", @"#00a600", @"#999900", @"#0000b2", @"#b200b2", @"#00a6b2", @"#bfbfbf",
		@"#666666", @"#e50000", @"#00d900", @"#e5e500", @"#0000ff", @"#e500e5", @"#00e5e5", @"#e5e5e5",
	];
	NSMutableArray *ansi = [NSMutableArray array];
	for (NSUInteger i = 0; i < 16; i++) {
		NSString *key = [NSString stringWithFormat:@"ANSI%@%@Color", i < 8 ? @"" : @"Bright", names[i % 8]];
		[ansi addObject:cssColor(color(key)) ?: defaults[i]];
	}
	out[@"ansi"] = ansi;
	return out;
}

static NSArray *appleLooks(NSDictionary *prefs) {
	NSMutableArray *out = [NSMutableArray array];
	NSDictionary *profiles = prefs[@"Window Settings"];
	if (![profiles isKindOfClass:[NSDictionary class]]) return out;
	for (NSString *name in [profiles.allKeys sortedArrayUsingSelector:@selector(localizedStandardCompare:)]) {
		NSDictionary *p = profiles[name];
		if (![p isKindOfClass:[NSDictionary class]]) continue;
		NSMutableDictionary *look = [NSMutableDictionary dictionary];
		look[@"id"] = [@"terminal:" stringByAppendingString:name];
		look[@"app"] = @"Terminal";
		look[@"profile"] = name;
		look[@"isDefault"] = @([name isEqualToString:string(prefs, @"Default Window Settings")]);
		look[@"light"] = appleColors(p, NO);
		look[@"dark"] = appleColors(p, YES);
		NSFont *font = unarchive(p, @"Font", [NSFont class]);
		putFont(look, font.fontName ?: @"SFMono-Regular", font ? font.pointSize : 11, font);
		look[@"lineHeight"] = @(number(p, @"FontHeightSpacing", 1));
		look[@"letterSpacing"] = @(number(p, @"FontWidthSpacing", 1));
		NSArray *cursors = @[@"block", @"underline", @"bar"];
		look[@"cursor"] = cursors[(NSUInteger)MAX(0, MIN(number(p, @"CursorType", 0), 2))];
		look[@"blink"] = @([p[@"CursorBlink"] boolValue]);
		look[@"scrollback"] = @(10000);
		look[@"optionIsMeta"] = @([p[@"useOptionAsMetaKey"] boolValue]);
		look[@"brightBold"] = @([p[@"UseBrightBold"] boolValue]);
		NSMutableArray *skipped = [NSMutableArray array];
		if (string(p, @"BackgroundImagePath").length || p[@"BackgroundImageBookmark"]) [skipped addObject:@"background image"];
		NSColor *background = unarchive(p, @"BackgroundColor", [NSColor class]);
		if (background && background.alphaComponent < 1) [skipped addObject:@"see-through background"];
		if (string(p, @"CommandString").length) [skipped addObject:@"start command"];
		look[@"skipped"] = skipped;
		[out addObject:look];
	}
	return out;
}

// terminalLooks gives an app's profiles as JSON, from its saved settings or
// from a property list. The caller frees it.
static char *terminalLooks(const char *domain, const void *plist, int length) {
	@autoreleasepool {
		@try {
			NSString *app = [NSString stringWithUTF8String:domain];
			NSDictionary *prefs = plist
				? [NSPropertyListSerialization propertyListWithData:[NSData dataWithBytes:plist length:length] options:0 format:nil error:nil]
				: [[NSUserDefaults standardUserDefaults] persistentDomainForName:app];
			if (![prefs isKindOfClass:[NSDictionary class]]) return NULL;
			NSArray *looks = [app isEqualToString:@"com.apple.Terminal"] ? appleLooks(prefs) : itermLooks(prefs);
			NSData *json = [NSJSONSerialization dataWithJSONObject:looks options:0 error:nil];
			if (!json) return NULL;
			char *out = calloc(json.length + 1, 1);
			memcpy(out, json.bytes, json.length);
			return out;
		} @catch (NSException *e) {
			NSLog(@"dgm: reading the profiles of %s: %@", domain, e.reason);
			return NULL;
		}
	}
}

static int processDir(int pid, char *out, int size) {
	struct proc_vnodepathinfo info;
	if (proc_pidinfo(pid, PROC_PIDVNODEPATHINFO, 0, &info, sizeof info) != sizeof info) return 0;
	return strlcpy(out, info.pvi_cdir.vip_path, size) > 0;
}

// clipboardFiles gives the files on a clipboard as a JSON list of paths. A
// picture without text is put in image instead, as PNG. The caller frees both.
static char *clipboardFiles(const char *name, void **image, int *size) {
	@autoreleasepool {
		@try {
			NSPasteboard *board = [NSPasteboard pasteboardWithName:[NSString stringWithUTF8String:name]];
			NSArray *urls = [board readObjectsForClasses:@[[NSURL class]] options:@{NSPasteboardURLReadingFileURLsOnlyKey: @YES}];
			NSMutableArray *paths = [NSMutableArray array];
			for (NSURL *url in urls) {
				NSString *path = url.filePathURL.path;
				if (path) [paths addObject:path];
			}
			if (!paths.count && ![board availableTypeFromArray:@[NSPasteboardTypeString]]) {
				NSData *png = [board dataForType:NSPasteboardTypePNG];
				if (!png) {
					NSData *tiff = [board dataForType:NSPasteboardTypeTIFF];
					if (tiff) png = [[NSBitmapImageRep imageRepWithData:tiff] representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
				}
				if (png.length && png.length < INT_MAX) {
					*image = malloc(png.length);
					memcpy(*image, png.bytes, png.length);
					*size = (int)png.length;
				}
			}
			NSData *json = [NSJSONSerialization dataWithJSONObject:paths options:0 error:nil];
			char *out = calloc(json.length + 1, 1);
			memcpy(out, json.bytes, json.length);
			return out;
		} @catch (NSException *e) {
			NSLog(@"dgm: reading the clipboard: %@", e.reason);
			return NULL;
		}
	}
}
*/
import "C"

import (
	"encoding/json"
	"log"
	"unsafe"

	"github.com/jakobluthman95/dogumentor/internal/terminal"
)

const (
	itermDomain    = "com.googlecode.iterm2"
	terminalDomain = "com.apple.Terminal"
)

// installedLooks are the profiles in the user's terminal apps, iTerm first.
func installedLooks() []terminal.Look {
	return append(readLooks(itermDomain, nil), readLooks(terminalDomain, nil)...)
}

func readLooks(domain string, plist []byte) []terminal.Look {
	name := C.CString(domain)
	defer C.free(unsafe.Pointer(name))
	var data unsafe.Pointer
	if len(plist) > 0 {
		data = C.CBytes(plist)
		defer C.free(data)
	}
	out := C.terminalLooks(name, data, C.int(len(plist)))
	if out == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(out))
	var looks []terminal.Look
	if err := json.Unmarshal([]byte(C.GoString(out)), &looks); err != nil {
		log.Println("dgm: reading the profiles of", domain+":", err)
		return nil
	}
	return looks
}

// processDir is the current folder of a process, or "".
func processDir(pid int) string {
	buf := make([]byte, 1024)
	if C.processDir(C.int(pid), (*C.char)(unsafe.Pointer(&buf[0])), C.int(len(buf))) == 0 {
		return ""
	}
	return C.GoString((*C.char)(unsafe.Pointer(&buf[0])))
}

const (
	copied  = "Apple CFPasteboard general"
	dragged = "Apple CFPasteboard drag"
)

// clipboardFiles are the files on a clipboard, or a picture as PNG.
func clipboardFiles(board string) (paths []string, png []byte) {
	name := C.CString(board)
	defer C.free(unsafe.Pointer(name))
	var image unsafe.Pointer
	var size C.int
	out := C.clipboardFiles(name, &image, &size)
	if image != nil {
		defer C.free(image)
		png = C.GoBytes(image, size)
	}
	if out == nil {
		return nil, png
	}
	defer C.free(unsafe.Pointer(out))
	if err := json.Unmarshal([]byte(C.GoString(out)), &paths); err != nil {
		log.Println("dgm: reading the clipboard:", err)
	}
	return paths, png
}
