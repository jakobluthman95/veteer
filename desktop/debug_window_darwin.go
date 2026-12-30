//go:build vtrdebug && darwin && !purego

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

static WKWebView *debugWebView(NSView *view) {
	if ([view isKindOfClass:[WKWebView class]]) return (WKWebView *)view;
	for (NSView *sub in view.subviews) {
		WKWebView *found = debugWebView(sub);
		if (found) return found;
	}
	return nil;
}

// showBehind puts the window outside the screens and lets it draw there. It
// never becomes the active window. It returns 0 if WebKit refused to draw.
static int showBehind(void *window) {
	NSWindow *w = (__bridge NSWindow *)window;
	WKWebView *webView = debugWebView(w.contentView);
	w.ignoresMouseEvents = YES;
	w.collectionBehavior = NSWindowCollectionBehaviorTransient | NSWindowCollectionBehaviorIgnoresCycle;
	int ok = 0;
	SEL draw = NSSelectorFromString(@"_setWindowOcclusionDetectionEnabled:");
	if ([webView respondsToSelector:draw]) {
		void (*set)(id, SEL, BOOL) = (void (*)(id, SEL, BOOL))[webView methodForSelector:draw];
		set(webView, draw, NO);
		ok = 1;
	}
	[w setFrameOrigin:NSMakePoint(-20000, -20000)];
	[w orderBack:nil];
	return ok;
}

// snapshot draws the page as a PNG, without bringing the window forward. It
// can't be called on the main thread. The caller frees the result.
static void *snapshot(void *window, int *size) {
	NSWindow *w = (__bridge NSWindow *)window;
	__block void *out = NULL;
	__block int length = 0;
	dispatch_semaphore_t done = dispatch_semaphore_create(0);
	dispatch_async(dispatch_get_main_queue(), ^{
		WKWebView *webView = debugWebView(w.contentView);
		if (!webView) {
			dispatch_semaphore_signal(done);
			return;
		}
		[webView takeSnapshotWithConfiguration:nil completionHandler:^(NSImage *image, NSError *error) {
			NSBitmapImageRep *rep = image ? [NSBitmapImageRep imageRepWithData:image.TIFFRepresentation] : nil;
			NSData *png = [rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
			if (png.length && png.length < INT_MAX) {
				out = malloc(png.length);
				memcpy(out, png.bytes, png.length);
				length = (int)png.length;
			}
			dispatch_semaphore_signal(done);
		}];
	});
	if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, 10 * NSEC_PER_SEC)) != 0) return NULL;
	*size = length;
	return out;
}
*/
import "C"

import (
	"errors"
	"log"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func init() {
	debugSnapshot = func(w *application.WebviewWindow) ([]byte, error) {
		p := w.NativeWindow()
		if p == nil {
			return nil, errors.New("the window isn't there yet")
		}
		var size C.int
		out := C.snapshot(p, &size)
		if out == nil {
			return nil, errors.New("couldn't draw the page")
		}
		defer C.free(out)
		return C.GoBytes(unsafe.Pointer(out), size), nil
	}
	debugShowBehind = func(w *application.WebviewWindow) {
		application.InvokeAsync(func() {
			if p := w.NativeWindow(); p != nil && C.showBehind(p) == 0 {
				log.Println("vtr: WebKit won't draw in the background")
			}
		})
	}
}
