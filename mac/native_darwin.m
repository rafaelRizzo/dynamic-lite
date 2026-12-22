// Tudo que o webview não alcança: geometria do Notch, nível da janela, mouse global, notificações.
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>
#include <stdlib.h>
#include <string.h>
#include "native_darwin.h"
#include "_cgo_export.h"

// largura de um Notch simulado em telas sem recorte (próximo ao de um MacBook Pro 14")
static const double kFakeNotchWidth = 190;
static const double kFallbackBarHeight = 24;

static BOOL acceptsFirstMouse(id self, SEL _cmd, NSEvent *event) { return YES; }

// sem isso, com outro app em foco, o primeiro clique só foca a janela e o webview não recebe o movimento do
// mouse (dicas e hover só funcionariam depois de clicar na Island)
static void acceptUnfocusedMouse(NSView *view) {
	if ([view isKindOfClass:WKWebView.class]) {
		class_replaceMethod(object_getClass(view), @selector(acceptsFirstMouse:), (IMP)acceptsFirstMouse, "c@:@");
		NSTrackingAreaOptions options = NSTrackingMouseMoved | NSTrackingActiveAlways | NSTrackingInVisibleRect;
		[view addTrackingArea:[[NSTrackingArea alloc] initWithRect:NSZeroRect options:options owner:view userInfo:nil]];
		return;
	}
	for (NSView *child in view.subviews) acceptUnfocusedMouse(child);
}

void dlConfigureWindow(void *window) {
	NSWindow *win = (__bridge NSWindow *)window;
	win.level = NSMainMenuWindowLevel + 3;
	win.hasShadow = NO;
	acceptUnfocusedMouse(win.contentView);
	// seletores de janela (AltTab e afins) descartam AXFloatingWindow antes de qualquer outra regra
	win.accessibilitySubrole = NSAccessibilityFloatingWindowSubrole;
}

// Transient some no Mission Control (a barra de mesas fica no topo, onde a Island está); Stationary continua visível.
void dlSetSpacesBehavior(void *window, bool allSpaces, bool hideInMissionControl) {
	NSWindowCollectionBehavior behavior = NSWindowCollectionBehaviorFullScreenAuxiliary | NSWindowCollectionBehaviorIgnoresCycle;
	if (allSpaces) behavior |= NSWindowCollectionBehaviorCanJoinAllSpaces;
	behavior |= hideInMissionControl ? NSWindowCollectionBehaviorTransient : NSWindowCollectionBehaviorStationary;
	((__bridge NSWindow *)window).collectionBehavior = behavior;
}

// cola a janela no topo central da tela
void dlPlaceWindow(void *window, double x, double y, double w, double h) {
	[(__bridge NSWindow *)window setFrame:NSMakeRect(x, y, w, h) display:YES];
}

// "auto" (com Notch, senão a principal), "main" ou o nome da tela; nome desconectado cai para "auto"
Geometry dlTargetScreen(const char *display) {
	NSArray<NSScreen *> *screens = NSScreen.screens;
	NSString *wanted = [NSString stringWithUTF8String:display];
	NSScreen *screen = nil;
	if ([wanted isEqualToString:@"main"]) {
		screen = screens.firstObject;
	} else if (![wanted isEqualToString:@"auto"]) {
		for (NSScreen *s in screens) {
			if ([s.localizedName isEqualToString:wanted]) { screen = s; break; }
		}
	}
	if (!screen) {
		for (NSScreen *s in screens) {
			if (s.safeAreaInsets.top > 0) { screen = s; break; }
		}
	}
	if (!screen) screen = screens.firstObject;
	if (!screen) return (Geometry){0};

	NSRect f = screen.frame;
	Geometry g = {f.origin.x, f.origin.y, f.size.width, f.size.height, 0, 0, false, true};
	double inset = screen.safeAreaInsets.top;
	if (inset > 0) {
		g.notchW = f.size.width - screen.auxiliaryTopLeftArea.size.width - screen.auxiliaryTopRightArea.size.width;
		g.notchH = inset;
		g.hasNotch = true;
	} else {
		double bar = NSMaxY(f) - NSMaxY(screen.visibleFrame);
		g.notchW = kFakeNotchWidth;
		g.notchH = bar > 0 ? bar : kFallbackBarHeight;
	}
	return g;
}

char *dlScreenNames(void) {
	NSMutableArray<NSString *> *names = [NSMutableArray array];
	for (NSScreen *s in NSScreen.screens) [names addObject:s.localizedName];
	return strdup([names componentsJoinedByString:@"\n"].UTF8String);
}

void dlMouseLocation(double *x, double *y) {
	NSPoint p = NSEvent.mouseLocation;
	*x = p.x;
	*y = p.y;
}

bool dlLeftButtonDown(void) { return NSEvent.pressedMouseButtons & 1; }

bool dlIsAppRunning(const char *bundleID) {
	@autoreleasepool {
		NSString *wanted = [NSString stringWithUTF8String:bundleID];
		for (NSRunningApplication *app in [NSRunningApplication runningApplicationsWithBundleIdentifier:wanted]) {
			if (!app.terminated) return true;
		}
		return false;
	}
}

void dlActivateApp(void) { [NSApp activateIgnoringOtherApps:YES]; }

void dlHaptic(void) {
	[NSHapticFeedbackManager.defaultPerformer performFeedbackPattern:NSHapticFeedbackPatternAlignment
	                                                 performanceTime:NSHapticFeedbackPerformanceTimeNow];
}

// observadores vivem o app inteiro
void dlObserve(void) {
	[NSNotificationCenter.defaultCenter addObserverForName:NSApplicationDidChangeScreenParametersNotification
	                                                object:nil
	                                                 queue:NSOperationQueue.mainQueue
	                                            usingBlock:^(NSNotification *n) { dlScreenChanged(); }];
	[NSDistributedNotificationCenter.defaultCenter addObserverForName:@"com.spotify.client.PlaybackStateChanged"
	                                                           object:nil
	                                                            queue:NSOperationQueue.mainQueue
	                                                       usingBlock:^(NSNotification *n) { dlSpotifyChanged(); }];
}

char *dlClipboardFiles(void) {
	@autoreleasepool {
		NSArray<NSURL *> *urls = [NSPasteboard.generalPasteboard readObjectsForClasses:@[ NSURL.class ]
		                                                                       options:@{NSPasteboardURLReadingFileURLsOnlyKey : @YES}];
		return strdup([[urls valueForKey:@"path"] componentsJoinedByString:@"\n"].UTF8String ?: "");
	}
}

bool dlClipboardPNG(const char *path) {
	@autoreleasepool {
		NSImage *image = [[NSImage alloc] initWithPasteboard:NSPasteboard.generalPasteboard];
		NSData *tiff = image.TIFFRepresentation;
		if (!tiff) return false;
		NSData *png = [[NSBitmapImageRep imageRepWithData:tiff] representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
		return [png writeToFile:[NSString stringWithUTF8String:path] atomically:YES];
	}
}

long long dlClipboardCount(void) { return NSPasteboard.generalPasteboard.changeCount; }

// texto copiado; NULL se não for texto ou se o app de origem marcou como sigiloso (gerenciador de senhas). Liberar com free.
char *dlClipboardText(void) {
	@autoreleasepool {
		NSPasteboard *pb = NSPasteboard.generalPasteboard;
		for (NSString *secret in @[ @"org.nspasteboard.ConcealedType", @"org.nspasteboard.TransientType", @"com.agilebits.onepassword" ]) {
			if ([pb.types containsObject:secret]) return NULL;
		}
		NSString *text = [pb stringForType:NSPasteboardTypeString];
		return text.length ? strdup(text.UTF8String) : NULL;
	}
}

static BOOL clipboardSecret(NSPasteboard *pb) {
	for (NSString *secret in @[ @"org.nspasteboard.ConcealedType", @"org.nspasteboard.TransientType", @"com.agilebits.onepassword" ]) {
		if ([pb.types containsObject:secret]) return YES;
	}
	return NO;
}

void *dlClipboardImage(int maxDim, size_t *len) {
	@autoreleasepool {
		NSPasteboard *pb = NSPasteboard.generalPasteboard;
		if (clipboardSecret(pb)) return NULL;
		NSData *tiff = [[[NSImage alloc] initWithPasteboard:pb] TIFFRepresentation];
		NSBitmapImageRep *rep = tiff ? [NSBitmapImageRep imageRepWithData:tiff] : nil;
		if (!rep || rep.pixelsWide < 1 || rep.pixelsHigh < 1) return NULL;
		NSInteger w = rep.pixelsWide, h = rep.pixelsHigh, big = MAX(w, h);
		if (maxDim > 0 && big > maxDim) {
			w = MAX(1, w * maxDim / big);
			h = MAX(1, h * maxDim / big);
			NSBitmapImageRep *small = [[NSBitmapImageRep alloc] initWithBitmapDataPlanes:NULL pixelsWide:w pixelsHigh:h bitsPerSample:8
			                                                             samplesPerPixel:4 hasAlpha:YES isPlanar:NO
			                                                              colorSpaceName:NSDeviceRGBColorSpace bytesPerRow:0 bitsPerPixel:0];
			[NSGraphicsContext saveGraphicsState];
			NSGraphicsContext.currentContext = [NSGraphicsContext graphicsContextWithBitmapImageRep:small];
			NSGraphicsContext.currentContext.imageInterpolation = NSImageInterpolationHigh;
			[rep drawInRect:NSMakeRect(0, 0, w, h)];
			[NSGraphicsContext restoreGraphicsState];
			rep = small;
		}
		NSData *png = [rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
		if (!png.length) return NULL;
		*len = png.length;
		void *out = malloc(png.length);
		memcpy(out, png.bytes, png.length);
		return out;
	}
}

long long dlClipboardSetPNG(const void *data, size_t len) {
	@autoreleasepool {
		NSPasteboard *pb = NSPasteboard.generalPasteboard;
		[pb clearContents];
		[pb setData:[NSData dataWithBytes:data length:len] forType:NSPasteboardTypePNG];
		return pb.changeCount;
	}
}
