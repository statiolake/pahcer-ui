// The Cocoa side of the resident app, compiled without ARC. Every pui* entry
// point may be called from any Go thread and dispatches to the main queue; the
// go* callbacks are called on the main thread.

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include "macapp_darwin.h"
#include "_cgo_export.h"

// The UI draws its own title bar of this height; the traffic lights stay
// native, centered in it. Matches --bar-base in the renderer's tokens.
static const CGFloat titleBarHeight = 40;
static const CGFloat trafficLightX = 14;

@interface PUIDelegate : NSObject <NSApplicationDelegate, NSWindowDelegate, WKUIDelegate, WKNavigationDelegate, WKScriptMessageHandler> {
@public
	NSMutableDictionary *windows; // NSNumber id -> NSWindow
}
@end

static PUIDelegate *delegate;

static NSString *str(const char *s) { return [NSString stringWithUTF8String:s ? s : ""]; }

// Started from a terminal, the system would leave the terminal in front.
static void activate(void) {
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
	[NSApp activateIgnoringOtherApps:YES];
#pragma clang diagnostic pop
}

// The page's background, so nothing flashes before the first paint.
static NSColor *background(void) {
	return [NSColor colorWithName:nil dynamicProvider:^NSColor *(NSAppearance *appearance) {
		NSAppearanceName name = [appearance bestMatchFromAppearancesWithNames:@[NSAppearanceNameAqua, NSAppearanceNameDarkAqua]];
		return [name isEqualToString:NSAppearanceNameDarkAqua]
			? [NSColor colorWithSRGBRed:0x17/255.0 green:0x18/255.0 blue:0x1b/255.0 alpha:1]
			: [NSColor whiteColor];
	}];
}

static void layoutTrafficLights(NSWindow *window) {
	NSButton *close = [window standardWindowButton:NSWindowCloseButton];
	NSButton *miniaturize = [window standardWindowButton:NSWindowMiniaturizeButton];
	NSButton *zoom = [window standardWindowButton:NSWindowZoomButton];
	if (!close || !miniaturize || !zoom) return;
	// The buttons live in a title bar container pinned to the top of the window.
	NSView *container = close.superview.superview;
	NSRect frame = container.frame;
	frame.size.height = titleBarHeight;
	frame.origin.y = window.frame.size.height - titleBarHeight;
	container.frame = frame;
	CGFloat spacing = miniaturize.frame.origin.x - close.frame.origin.x;
	CGFloat y = (titleBarHeight - close.frame.size.height) / 2;
	[close setFrameOrigin:NSMakePoint(trafficLightX, y)];
	[miniaturize setFrameOrigin:NSMakePoint(trafficLightX + spacing, y)];
	[zoom setFrameOrigin:NSMakePoint(trafficLightX + 2 * spacing, y)];
}

static BOOL isSameOrigin(NSURL *a, NSURL *b) {
	return [a.scheme isEqualToString:b.scheme] && [a.host isEqualToString:b.host] && [a.port isEqual:b.port];
}

@implementation PUIDelegate

- (instancetype)init {
	if ((self = [super init])) windows = [[NSMutableDictionary alloc] init];
	return self;
}

- (void)applicationDidFinishLaunching:(NSNotification *)notification { goReady(); }

// Closing the last window leaves the app running in the Dock.
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)app { return NO; }

- (BOOL)applicationShouldHandleReopen:(NSApplication *)app hasVisibleWindows:(BOOL)visible {
	if (windows.count == 0) {
		goReopen();
		return NO;
	}
	return YES;
}

- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)app {
	goWillTerminate();
	return NSTerminateNow;
}

- (void)windowWillClose:(NSNotification *)notification {
	NSWindow *window = notification.object;
	NSNumber *key = nil;
	for (NSNumber *candidate in windows) {
		if (windows[candidate] == window) key = candidate;
	}
	if (!key) return;
	[[window retain] autorelease];
	[[key retain] autorelease];
	WKWebView *webView = (WKWebView *)window.contentView;
	[webView stopLoading];
	webView.UIDelegate = nil;
	webView.navigationDelegate = nil;
	[webView.configuration.userContentController removeScriptMessageHandlerForName:@"pahcerWindow"];
	window.delegate = nil;
	[windows removeObjectForKey:key];
	goWindowClosed(key.intValue);
}

- (void)windowDidResize:(NSNotification *)notification { layoutTrafficLights(notification.object); }
- (void)windowDidExitFullScreen:(NSNotification *)notification { layoutTrafficLights(notification.object); }

// The web content lies under the title bar, so the page asks for window moves.
- (void)userContentController:(WKUserContentController *)controller didReceiveScriptMessage:(WKScriptMessage *)message {
	NSWindow *window = message.webView.window;
	NSEvent *event = NSApp.currentEvent;
	if ([message.body isEqual:@"drag"] && event) {
		[window performWindowDragWithEvent:event];
	} else if ([message.body isEqual:@"zoom"]) {
		[window performZoom:nil];
	}
}

// Links leaving the app open in the browser; so do new windows.
- (void)webView:(WKWebView *)webView decidePolicyForNavigationAction:(WKNavigationAction *)action decisionHandler:(void (^)(WKNavigationActionPolicy))decisionHandler {
	NSURL *target = action.request.URL;
	if (action.navigationType == WKNavigationTypeLinkActivated && !isSameOrigin(target, webView.URL)) {
		[[NSWorkspace sharedWorkspace] openURL:target];
		decisionHandler(WKNavigationActionPolicyCancel);
		return;
	}
	decisionHandler(WKNavigationActionPolicyAllow);
}

- (WKWebView *)webView:(WKWebView *)webView createWebViewWithConfiguration:(WKWebViewConfiguration *)configuration forNavigationAction:(WKNavigationAction *)action windowFeatures:(WKWindowFeatures *)features {
	if (action.request.URL) [[NSWorkspace sharedWorkspace] openURL:action.request.URL];
	return nil;
}

// WKWebView silently ignores window.alert and window.confirm without these.
- (void)webView:(WKWebView *)webView runJavaScriptAlertPanelWithMessage:(NSString *)message initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(void))completionHandler {
	NSAlert *alert = [[[NSAlert alloc] init] autorelease];
	alert.messageText = message;
	[alert beginSheetModalForWindow:webView.window completionHandler:^(NSModalResponse response) { completionHandler(); }];
}

- (void)webView:(WKWebView *)webView runJavaScriptConfirmPanelWithMessage:(NSString *)message initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(BOOL))completionHandler {
	NSAlert *alert = [[[NSAlert alloc] init] autorelease];
	alert.messageText = message;
	[alert addButtonWithTitle:@"OK"];
	[alert addButtonWithTitle:@"キャンセル"];
	[alert beginSheetModalForWindow:webView.window completionHandler:^(NSModalResponse response) {
		completionHandler(response == NSAlertFirstButtonReturn);
	}];
}

- (void)webView:(WKWebView *)webView runJavaScriptTextInputPanelWithPrompt:(NSString *)prompt defaultText:(NSString *)defaultText initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(NSString *))completionHandler {
	NSAlert *alert = [[[NSAlert alloc] init] autorelease];
	alert.messageText = prompt;
	[alert addButtonWithTitle:@"OK"];
	[alert addButtonWithTitle:@"キャンセル"];
	NSTextField *field = [[[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 320, 24)] autorelease];
	field.stringValue = defaultText ?: @"";
	alert.accessoryView = field;
	alert.window.initialFirstResponder = field;
	[alert beginSheetModalForWindow:webView.window completionHandler:^(NSModalResponse response) {
		completionHandler(response == NSAlertFirstButtonReturn ? field.stringValue : nil);
	}];
}

- (void)openFolder:(id)sender { puiChooseDirectory(); }

@end

static NSMenuItem *item(NSString *title, SEL action, NSString *key, id target) {
	NSMenuItem *i = [[[NSMenuItem alloc] initWithTitle:title action:action keyEquivalent:key] autorelease];
	i.target = target;
	return i;
}

static void addSubmenu(NSMenu *bar, NSMenu *menu) {
	NSMenuItem *holder = [[[NSMenuItem alloc] init] autorelease];
	holder.submenu = menu;
	[bar addItem:holder];
}

// Items without a target go to the focused view: without the Edit items,
// ⌘C / ⌘V / ⌘A do nothing in the WebView. There is no reload: ⌘R runs pahcer.
static void installMenu(void) {
	NSMenu *bar = [[[NSMenu alloc] init] autorelease];

	NSMenu *app = [[[NSMenu alloc] init] autorelease];
	[app addItem:item(@"Pahcer UI を隠す", @selector(hide:), @"h", NSApp)];
	NSMenuItem *others = item(@"ほかを隠す", @selector(hideOtherApplications:), @"h", NSApp);
	others.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagOption;
	[app addItem:others];
	[app addItem:item(@"すべてを表示", @selector(unhideAllApplications:), @"", NSApp)];
	[app addItem:[NSMenuItem separatorItem]];
	[app addItem:item(@"Pahcer UI を終了", @selector(terminate:), @"q", NSApp)];
	addSubmenu(bar, app);

	NSMenu *file = [[[NSMenu alloc] initWithTitle:@"ファイル"] autorelease];
	[file addItem:item(@"フォルダを開く…", @selector(openFolder:), @"o", delegate)];
	[file addItem:[NSMenuItem separatorItem]];
	[file addItem:item(@"ウィンドウを閉じる", @selector(performClose:), @"w", nil)];
	addSubmenu(bar, file);

	NSMenu *edit = [[[NSMenu alloc] initWithTitle:@"編集"] autorelease];
	[edit addItem:item(@"取り消す", @selector(undo:), @"z", nil)];
	NSMenuItem *redo = item(@"やり直す", @selector(redo:), @"z", nil);
	redo.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagShift;
	[edit addItem:redo];
	[edit addItem:[NSMenuItem separatorItem]];
	[edit addItem:item(@"カット", @selector(cut:), @"x", nil)];
	[edit addItem:item(@"コピー", @selector(copy:), @"c", nil)];
	[edit addItem:item(@"ペースト", @selector(paste:), @"v", nil)];
	[edit addItem:item(@"すべてを選択", @selector(selectAll:), @"a", nil)];
	addSubmenu(bar, edit);

	NSMenu *window = [[[NSMenu alloc] initWithTitle:@"ウィンドウ"] autorelease];
	[window addItem:item(@"しまう", @selector(performMiniaturize:), @"m", nil)];
	[window addItem:item(@"拡大/縮小", @selector(performZoom:), @"", nil)];
	[window addItem:[NSMenuItem separatorItem]];
	[window addItem:item(@"すべてを手前に移動", @selector(arrangeInFront:), @"", NSApp)];
	addSubmenu(bar, window);
	NSApp.windowsMenu = window;

	NSApp.mainMenu = bar;
}

void puiRun(const void *icon, int iconLength) {
	@autoreleasepool {
		[NSApplication sharedApplication];
		NSApp.activationPolicy = NSApplicationActivationPolicyRegular;
		delegate = [[PUIDelegate alloc] init];
		NSApp.delegate = delegate;
		installMenu();
		NSImage *image = [[[NSImage alloc] initWithData:[NSData dataWithBytes:icon length:iconLength]] autorelease];
		if (image) NSApp.applicationIconImage = image;
	}
	[NSApp run];
}

void puiOpenWindow(int id, const char *title, const char *url, const char *frameName) {
	@autoreleasepool {
		NSString *t = str(title), *frame = str(frameName);
		NSURL *u = [NSURL URLWithString:str(url)];
		dispatch_async(dispatch_get_main_queue(), ^{
			NSRect rect = NSMakeRect(0, 0, 1280, 860);
			NSWindow *window = [[NSWindow alloc] initWithContentRect:rect
				styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable | NSWindowStyleMaskFullSizeContentView
				backing:NSBackingStoreBuffered defer:NO];
			window.releasedWhenClosed = NO;
			window.title = t;
			window.titleVisibility = NSWindowTitleHidden;
			window.titlebarAppearsTransparent = YES;
			window.backgroundColor = background();

			WKWebViewConfiguration *config = [[WKWebViewConfiguration alloc] init];
			[config.preferences setValue:@YES forKey:@"fullScreenEnabled"];
			[config.preferences setValue:@YES forKey:@"javaScriptCanAccessClipboard"];
			[config.preferences setValue:@YES forKey:@"DOMPasteAllowed"];
			[config.userContentController addScriptMessageHandler:delegate name:@"pahcerWindow"];
			WKWebView *webView = [[WKWebView alloc] initWithFrame:rect configuration:config];
			[config release];
			[webView setValue:@NO forKey:@"drawsBackground"];
			webView.UIDelegate = delegate;
			webView.navigationDelegate = delegate;
			if (@available(macOS 13.3, *)) webView.inspectable = YES;
			window.contentView = webView;
			[webView release];

			if (![window setFrameUsingName:frame]) [window center];
			[window setFrameAutosaveName:frame];
			window.delegate = delegate;
			delegate->windows[@(id)] = window;
			[window release];

			[webView loadRequest:[NSURLRequest requestWithURL:u]];
			[window makeKeyAndOrderFront:nil];
			layoutTrafficLights(window);
			activate();
		});
	}
}

void puiFocusWindow(int id) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *window = delegate->windows[@(id)];
		if (!window) return;
		if (window.miniaturized) [window deminiaturize:nil];
		[window makeKeyAndOrderFront:nil];
		activate();
	});
}

void puiShowError(const char *message) {
	@autoreleasepool {
		NSString *text = str(message);
		dispatch_async(dispatch_get_main_queue(), ^{
			NSAlert *alert = [[[NSAlert alloc] init] autorelease];
			alert.alertStyle = NSAlertStyleWarning;
			alert.messageText = @"Pahcer UI";
			alert.informativeText = text;
			activate();
			[alert runModal];
		});
	}
}

void puiChooseDirectory(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSOpenPanel *panel = [NSOpenPanel openPanel];
		panel.canChooseFiles = NO;
		panel.canChooseDirectories = YES;
		panel.message = @"Pahcer のワークスペースを開く";
		activate();
		if ([panel runModal] == NSModalResponseOK) goOpenDirectory((char *)panel.URL.path.UTF8String);
	});
}

void puiTerminate(void) {
	dispatch_async(dispatch_get_main_queue(), ^{ [NSApp terminate:nil]; });
}

void puiEvaluate(int windowID, const char *script) {
	@autoreleasepool {
		NSString *source = str(script);
		dispatch_async(dispatch_get_main_queue(), ^{
			NSWindow *window = delegate->windows[@(windowID)];
			[(WKWebView *)window.contentView evaluateJavaScript:source completionHandler:^(id result, NSError *error) {
				NSLog(@"evaluate: result=%@ error=%@", result, error);
			}];
		});
	}
}

void puiSnapshot(int id, const char *path) {
	@autoreleasepool {
		NSString *file = str(path);
		dispatch_async(dispatch_get_main_queue(), ^{
			NSWindow *window = delegate->windows[@(id)];
			[(WKWebView *)window.contentView takeSnapshotWithConfiguration:nil completionHandler:^(NSImage *image, NSError *error) {
				NSData *png = [[NSBitmapImageRep imageRepWithData:image.TIFFRepresentation] representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
				[png writeToFile:file atomically:YES];
			}];
		});
	}
}
