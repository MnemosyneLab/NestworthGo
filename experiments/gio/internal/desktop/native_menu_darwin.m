//go:build darwin && !ios && cgo

#import <AppKit/AppKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>

#include "native_menu_darwin.h"

extern void nestworthNativeDialogDone(uintptr_t token, int status, char *path);
extern void nestworthNativeWindowClosed(uint64_t token);

// All AppKit state below lives on the main thread. The Go view/frame owner and
// background dialog workers enqueue work; none dispatch_sync or await AppKit
// while processing a Gio event.
static __weak NSView *mainView;
static uint64_t mainViewToken;
static BOOL quitRequested;
static uintptr_t activeDialogToken;
static NSWindow *activeDialogWindow;
static id dialogEscapeMonitor;
static id dialogEndObserver;
static id quitSheetObserver;
static id ownerCloseObserver;
static __weak NSWindow *observedCloseWindow;
static uint64_t ownerCloseGeneration;
static BOOL ownerCloseObserved;
static __weak NSWindow *activeDialogParent;
static NSArray<NSString *> *menuLabels;
static NSString *aboutName, *aboutVersion, *aboutBuild, *aboutCredits;

static void finishDialog(uintptr_t token, int status, NSString *path) {
    if (activeDialogToken != token) return;
    activeDialogToken = 0;
    if (dialogEscapeMonitor) {
        [NSEvent removeMonitor:dialogEscapeMonitor];
        dialogEscapeMonitor = nil;
    }
    if (dialogEndObserver) {
        [NSNotificationCenter.defaultCenter removeObserver:dialogEndObserver];
        dialogEndObserver = nil;
    }
    activeDialogWindow = nil;
    activeDialogParent = nil;
    nestworthNativeDialogDone(token, status, (char *)path.UTF8String);
}

// AppKit normally delivers the panel's completion. If an owning window
// reports that its sheet ended, but no result arrives, a detached/invisible
// panel must not leave a Go worker waiting forever. Never infer that Save
// was accepted; this is an error, not a fabricated selection or cancellation.
static void watchDialogEnd(uintptr_t token, NSWindow *parent, NSWindow *panel) {
    __weak NSWindow *expectedParent = parent;
    __weak NSWindow *expectedPanel = panel;
    dialogEndObserver = [NSNotificationCenter.defaultCenter
        addObserverForName:NSWindowDidEndSheetNotification object:parent
        queue:NSOperationQueue.mainQueue usingBlock:^(NSNotification *note) {
            dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 350 * NSEC_PER_MSEC),
                dispatch_get_main_queue(), ^{
                    if (activeDialogToken != token) return;
                    NSWindow *owner = expectedParent;
                    NSWindow *sheet = expectedPanel;
                    // A still-live outer sheet (including the Go-to-Folder
                    // child transition) is not timed out.
                    if (sheet && (owner.attachedSheet == sheet || sheet.isVisible)) return;
                    finishDialog(token, -2, nil);
                });
        }];
}

// Explicit Quit cancels nested sheets inside-out, including a file panel's
// Go-to-Folder sheet. End only the child's actual attachment.
static void cancelAttachedChildren(NSWindow *parent) {
    NSWindow *child = parent.attachedSheet;
    if (!child) return;
    cancelAttachedChildren(child);
    if (parent.attachedSheet == child) {
        [parent endSheet:child returnCode:NSModalResponseCancel];
    }
    [child orderOut:nil];
}

static void cancelDialog(void) {
    uintptr_t token = activeDialogToken;
    if (!token) return;
    NSWindow *parent = activeDialogParent;
    NSWindow *sheet = activeDialogWindow;
    cancelAttachedChildren(sheet);
    if (parent.attachedSheet == sheet) {
        [parent endSheet:sheet returnCode:NSModalResponseCancel];
    }
    [sheet orderOut:nil];
    // Also release the worker if AppKit destroyed/detached the sheet without
    // delivering its completion yet. A later completion ignores this token.
    finishDialog(token, 0, nil);
}

static void removeQuitSheetObserver(void) {
    if (quitSheetObserver) {
        [NSNotificationCenter.defaultCenter removeObserver:quitSheetObserver];
        quitSheetObserver = nil;
    }
}

static void removeOwnerCloseObserver(void) {
    if (ownerCloseObserver) {
        [NSNotificationCenter.defaultCenter removeObserver:ownerCloseObserver];
        ownerCloseObserver = nil;
    }
}

static void retireCloseOwner(void) {
    removeOwnerCloseObserver();
    observedCloseWindow = nil;
    ownerCloseGeneration++;
    ownerCloseObserved = NO;
}

// Gio's Darwin DestroyEvent is tied to GioView deallocation rather than
// NSWindow closure. The window can actually close and its view detach while
// AppKit or an accessibility client still retains the native objects. Observe
// the real owning window, never a picker/About window or a mere view detach.
static void observeCloseOwner(NSWindow *window) {
    if (!window || observedCloseWindow == window) return;
    retireCloseOwner();
    observedCloseWindow = window;
    uint64_t token = mainViewToken, generation = ownerCloseGeneration;
    __weak NSWindow *expectedWindow = window;
    // Do not hold the owner in the notification filter or closure. Notification
    // delivery is synchronous on AppKit's main thread; defer the Go signal
    // until a later main-queue turn, outside the native close callbacks.
    ownerCloseObserver = [NSNotificationCenter.defaultCenter
        addObserverForName:NSWindowWillCloseNotification object:nil
        queue:nil usingBlock:^(NSNotification *note) {
            NSWindow *owner = expectedWindow;
            if (!owner || note.object != owner || observedCloseWindow != owner ||
                token != mainViewToken || generation != ownerCloseGeneration || ownerCloseObserved) return;
            ownerCloseObserved = YES;
            removeOwnerCloseObserver();
            dispatch_async(dispatch_get_main_queue(), ^{
                if (token == mainViewToken && generation == ownerCloseGeneration && ownerCloseObserved) {
                    nestworthNativeWindowClosed(token);
                }
            });
        }];
}

static void closeOwningWindow(void) {
    NSWindow *window = mainView.window;
    uint64_t ownerToken = mainViewToken;
    NSWindow *originalDialog = activeDialogWindow;
    cancelDialog();
    if (!window) return; // Startup may not have published its view yet.
    observeCloseOwner(window);
    if (ownerCloseObserved) return;
    dispatch_async(dispatch_get_main_queue(), ^{
        if (ownerToken != mainViewToken || window != mainView.window) return;
        if (ownerCloseObserved) return;
        removeQuitSheetObserver();
        if (!window.attachedSheet) {
            [window performClose:nil];
            return;
        }
        // A sheet can still be detaching asynchronously. Closing its parent
        // while attached may be ignored; request one close after detachment
        // instead of repeatedly closing or bypassing the window delegate.
        __weak NSWindow *expectedWindow = window;
        quitSheetObserver = [NSNotificationCenter.defaultCenter
            addObserverForName:NSWindowDidEndSheetNotification object:window
            queue:NSOperationQueue.mainQueue usingBlock:^(NSNotification *note) {
                removeQuitSheetObserver();
                dispatch_async(dispatch_get_main_queue(), ^{
                    NSWindow *owner = expectedWindow;
                    if (ownerToken == mainViewToken && owner && owner == mainView.window && !owner.attachedSheet) {
                        if (!ownerCloseObserved) [owner performClose:nil];
                    }
                });
            }];
        // If AppKit is still detaching our original sheet, never end it
        // twice. Otherwise retire the actual remaining chain on explicit Quit.
        if (window.attachedSheet != originalDialog) cancelAttachedChildren(window);
    });
}

// Gio's default Quit menu calls NSApp terminate: and has no Go shutdown
// callback. Intercept *all* normal application termination requests (including
// Dock Quit) and use the same window-close path as the red traffic light.
// Do not remove this guard after the view is destroyed: Go must first drain
// its workers, fence business writers and release the instance lock.
@interface NestworthApplicationDelegate : NSObject <NSApplicationDelegate>
@property(nonatomic, strong) id<NSApplicationDelegate> original;
@end
@implementation NestworthApplicationDelegate
- (BOOL)respondsToSelector:(SEL)selector {
    return [super respondsToSelector:selector] || [self.original respondsToSelector:selector];
}
- (id)forwardingTargetForSelector:(SEL)selector {
    if ([self.original respondsToSelector:selector]) return self.original;
    return [super forwardingTargetForSelector:selector];
}
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
    quitRequested = YES;
    closeOwningWindow();
    return NSTerminateCancel;
}
@end

static NestworthApplicationDelegate *applicationDelegate;
static id launchObserver;

static void prepareQuitGuard(void) {
    if (applicationDelegate || !NSApp.delegate) return;
    applicationDelegate = [NestworthApplicationDelegate new];
    applicationDelegate.original = NSApp.delegate;
    NSApp.delegate = applicationDelegate;
}

void nestworthPrepareNativeApplication(void) {
    // Gio's delegate is installed inside app.Main before this notification.
    // Observe from the already-locked main thread before startup begins, not
    // from a database worker; preserve its URL and other delegate callbacks.
    @autoreleasepool {
        if (launchObserver || applicationDelegate) return;
        launchObserver = [NSNotificationCenter.defaultCenter addObserverForName:NSApplicationDidFinishLaunchingNotification
            object:nil queue:nil usingBlock:^(NSNotification *note) {
                [NSNotificationCenter.defaultCenter removeObserver:launchObserver];
                launchObserver = nil;
                // Do not interrupt Gio's own launch notification callback.
                dispatch_async(dispatch_get_main_queue(), ^{ prepareQuitGuard(); });
            }];
    }
}

@interface NestworthMenuActions : NSObject
@end
@implementation NestworthMenuActions
- (void)about:(id)sender {
    NSMutableDictionary *options = [NSMutableDictionary dictionary];
    if (aboutName) options[@"ApplicationName"] = aboutName;
    if (aboutVersion) options[@"Version"] = aboutVersion;
    if (aboutBuild) options[@"ApplicationVersion"] = aboutBuild;
    if (aboutCredits) options[@"Credits"] = [[NSAttributedString alloc] initWithString:aboutCredits];
    [NSApp orderFrontStandardAboutPanelWithOptions:options];
}

- (void)edit:(NSMenuItem *)sender {
    NSArray *specification = sender.representedObject;
    NSView *view = mainView;
    NSWindow *window = view.window;
    // Native sheet fields and the system About panel retain the standard
    // responder-chain actions. Gio editors own their own selection/undo/IME,
    // so deliver the existing Gio keyboard command to the *local* focused
    // Gio view; never post a global synthetic keyboard event.
    if (!view || window != NSApp.keyWindow || window.firstResponder != view || window.attachedSheet) {
        [NSApp sendAction:NSSelectorFromString(specification[3]) to:nil from:sender];
        return;
    }
    NSString *characters = specification[0];
    unsigned short keyCode = [specification[1] unsignedShortValue];
    NSEventModifierFlags modifiers = [specification[2] unsignedLongLongValue];
    NSTimeInterval timestamp = NSProcessInfo.processInfo.systemUptime;
    NSEvent *down = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint
        modifierFlags:modifiers timestamp:timestamp windowNumber:window.windowNumber
        context:nil characters:characters charactersIgnoringModifiers:characters
        isARepeat:NO keyCode:keyCode];
    NSEvent *up = [NSEvent keyEventWithType:NSEventTypeKeyUp location:NSZeroPoint
        modifierFlags:modifiers timestamp:timestamp windowNumber:window.windowNumber
        context:nil characters:characters charactersIgnoringModifiers:characters
        isARepeat:NO keyCode:keyCode];
    if (down) [view keyDown:down];
    if (up && view.window == window) [view keyUp:up];
}

- (void)learnMore:(id)sender {
    // The Wails stock Help action points to the Wails framework website.
    // Here the same native Help entry opens the product documentation in
    // the user's browser, without replacing the application's only window.
    [NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:@"https://github.com/MnemosyneLab/NestworthGo"]];
}
@end

static NestworthMenuActions *menuActions;

static NSString *label(MenuLabel index) {
    return menuLabels[index];
}

static NSMenuItem *addItem(NSMenu *menu, MenuLabel index, SEL selector, id target,
                           NSString *key, NSEventModifierFlags modifiers) {
    NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:label(index)
        action:selector keyEquivalent:key ?: @""];
    item.target = target;
    item.keyEquivalentModifierMask = modifiers;
    [menu addItem:item];
    return item;
}

static void addEdit(NSMenu *menu, MenuLabel index, NSString *key,
                    NSEventModifierFlags menuModifiers, NSString *characters, unsigned short keyCode,
                    NSEventModifierFlags eventModifiers, NSString *selector) {
    NSMenuItem *item = addItem(menu, index, @selector(edit:), menuActions, key, menuModifiers);
    item.representedObject = @[characters, @(keyCode), @(eventModifiers), selector];
}

static NSMenu *addMenu(NSMenu *parent, MenuLabel index) {
    NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:label(index)
        action:nil keyEquivalent:@""];
    NSMenu *menu = [[NSMenu alloc] initWithTitle:label(index)];
    item.submenu = menu;
    [parent addItem:item];
    return menu;
}

static void separator(NSMenu *menu) { [menu addItem:NSMenuItem.separatorItem]; }

static void installMenu(void) {
    if (menuLabels.count != MenuLabelCount) return;
    if (!menuActions) menuActions = [NestworthMenuActions new];
    const NSEventModifierFlags command = NSEventModifierFlagCommand;
    const NSEventModifierFlags shift = NSEventModifierFlagShift;
    const NSEventModifierFlags option = NSEventModifierFlagOption;
    const NSEventModifierFlags control = NSEventModifierFlagControl;
    NSMenu *bar = [NSMenu new];

    NSMenu *app = addMenu(bar, MenuApp);
    addItem(app, MenuAbout, @selector(about:), menuActions, @"", 0);
    separator(app);
    NSMenu *services = addMenu(app, MenuServices);
    NSApp.servicesMenu = services;
    separator(app);
    addItem(app, MenuHide, @selector(hide:), NSApp, @"h", command);
    addItem(app, MenuHideOthers, @selector(hideOtherApplications:), NSApp, @"h", command|option);
    addItem(app, MenuShowAll, @selector(unhideAllApplications:), NSApp, @"", 0);
    separator(app);
    addItem(app, MenuQuit, @selector(terminate:), NSApp, @"q", command);

    NSMenu *file = addMenu(bar, MenuFile);
    addItem(file, MenuClose, @selector(performClose:), nil, @"w", command);

    NSMenu *edit = addMenu(bar, MenuEdit);
    addEdit(edit, MenuUndo, @"z", command, @"z", 6, command, @"undo:");
    addEdit(edit, MenuRedo, @"z", command|shift, @"Z", 6, command|shift, @"redo:");
    separator(edit);
    addEdit(edit, MenuCut, @"x", command, @"x", 7, command, @"cut:");
    addEdit(edit, MenuCopy, @"c", command, @"c", 8, command, @"copy:");
    addEdit(edit, MenuPaste, @"v", command, @"v", 9, command, @"paste:");
    // Gio editors are plain text; a style-matching paste is the same paste.
    addEdit(edit, MenuPasteStyle, @"v", command|option|shift, @"v", 9, command, @"pasteAsPlainText:");
    addEdit(edit, MenuDelete, @"", 0, @"\177", 51, 0, @"delete:");
    addEdit(edit, MenuSelectAll, @"a", command, @"a", 0, command, @"selectAll:");
    separator(edit);
    NSMenu *speech = addMenu(edit, MenuSpeech);
    addItem(speech, MenuStartSpeech, @selector(startSpeaking:), nil, @"", 0);
    addItem(speech, MenuStopSpeech, @selector(stopSpeaking:), nil, @"", 0);

    NSMenu *view = addMenu(bar, MenuView);
    // WebView reload, zoom and developer tools are specific to the Wails
    // toolkit; do not rebuild an active financial draft to imitate reload.
    addItem(view, MenuFullscreen, @selector(toggleFullScreen:), nil, @"f", command|control);

    NSMenu *window = addMenu(bar, MenuWindow);
    addItem(window, MenuMinimize, @selector(performMiniaturize:), nil, @"m", command);
    addItem(window, MenuZoom, @selector(performZoom:), nil, @"", 0);
    separator(window);
    addItem(window, MenuFront, @selector(arrangeInFront:), NSApp, @"", 0);
    NSApp.windowsMenu = window;

    NSMenu *help = addMenu(bar, MenuHelp);
    addItem(help, MenuLearnMore, @selector(learnMore:), menuActions, @"", 0);
    NSApp.helpMenu = help;

    NSApp.mainMenu = bar;
}

static NSString *copiedString(const char *text) {
    return text ? ([NSString stringWithUTF8String:text] ?: @"") : @"";
}

void nestworthPublishNativeMenu(const char *labels, const char *name, const char *version,
                               const char *build, const char *credits) {
    @autoreleasepool {
        NSArray *strings = [copiedString(labels) componentsSeparatedByString:@"\n"];
        NSString *n = copiedString(name), *v = copiedString(version),
            *b = copiedString(build), *c = copiedString(credits);
        dispatch_async(dispatch_get_main_queue(), ^{
            prepareQuitGuard();
            menuLabels = strings;
            aboutName = n;
            aboutVersion = v;
            aboutBuild = b;
            aboutCredits = c;
            installMenu();
        });
    }
}

void nestworthAttachNativeMenu(uint64_t token, uintptr_t viewRef) {
    NSView *view = (__bridge NSView *)(void *)viewRef;
    dispatch_async(dispatch_get_main_queue(), ^{
        prepareQuitGuard();
        if (token < mainViewToken) return;
        if (token != mainViewToken) retireCloseOwner();
        mainViewToken = token;
        mainView = view;
        // A nil ViewEvent during teardown is not a new owner: preserve
        // the latched actual close and its queued terminal signal.
        if (view) observeCloseOwner(view.window);
        if (quitRequested) closeOwningWindow();
    });
}

void nestworthRequestNativeClose(uint64_t token) {
    // The Gio event loop must return to Event() before AppKit enters
    // the synchronous windowShouldClose/Gio ClosingEvent callback.
    // Never perform or terminate directly from the Go frame handler.
    dispatch_async(dispatch_get_main_queue(), ^{
        if (mainViewToken != token || !mainView) return;
        quitRequested = YES;
        closeOwningWindow();
    });
}

void nestworthDetachNativeMenu(uint64_t token) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (mainViewToken != token) return;
        cancelDialog();
        removeQuitSheetObserver();
        retireCloseOwner();
        mainView = nil;
    });
}

void nestworthPromptNativeDialog(uintptr_t token, int kind, const char *title,
                                const char *message, const char *file, const char *ext,
                                const char *accept, const char *cancel) {
    @autoreleasepool {
        NSString *caption = copiedString(title), *detail = copiedString(message),
            *filename = copiedString(file), *extension = copiedString(ext),
            *positive = copiedString(accept), *negative = copiedString(cancel);
        dispatch_async(dispatch_get_main_queue(), ^{
            NSWindow *parent = mainView.window;
            if (quitRequested) {
                nestworthNativeDialogDone(token, 0, NULL);
                return;
            }
            if (!parent || activeDialogToken || parent.attachedSheet) {
                nestworthNativeDialogDone(token, -1, NULL);
                return;
            }
            activeDialogToken = token;
            activeDialogParent = parent;
            if (kind == 2) {
                NSAlert *alert = [NSAlert new];
                alert.alertStyle = NSAlertStyleWarning;
                alert.messageText = caption;
                alert.informativeText = detail;
                // Put Cancel in the native default-button position as well
                // as explicitly setting the default cell. Even if AppKit
                // recomputes button key equivalents when attaching the
                // sheet, Return cannot become destructive.
                NSButton *cancelButton = [alert addButtonWithTitle:negative];
                NSButton *replace = [alert addButtonWithTitle:positive];
                replace.keyEquivalent = @"";
                cancelButton.keyEquivalent = @"\r";
                alert.window.defaultButtonCell = (NSButtonCell *)cancelButton.cell;
                activeDialogWindow = alert.window;
                watchDialogEnd(token, parent, alert.window);
                // Return chooses Cancel. Escape is likewise cancellation for
                // every locale, even when the cancel button's title is translated.
                __weak NSWindow *alertWindow = alert.window;
                dialogEscapeMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown
                    handler:^NSEvent *(NSEvent *event) {
                        if (event.window == alertWindow && event.keyCode == 53) {
                            cancelDialog();
                            return nil;
                        }
                        return event;
                    }];
                [alert beginSheetModalForWindow:parent completionHandler:^(NSModalResponse response) {
                    finishDialog(token, response == NSAlertSecondButtonReturn ? 1 : 0, nil);
                }];
                return;
            }
            NSSavePanel *panel;
            if (kind == 1) {
                NSOpenPanel *open = [NSOpenPanel openPanel];
                open.canChooseFiles = YES;
                open.canChooseDirectories = NO;
                open.allowsMultipleSelection = NO;
                open.canCreateDirectories = NO;
                panel = open;
            } else if (kind == 0) {
                panel = [NSSavePanel savePanel];
                panel.canCreateDirectories = YES;
            } else {
                finishDialog(token, -1, nil);
                return;
            }
            panel.title = caption;
            panel.message = detail;
            panel.prompt = positive;
            if (extension.length > 0) {
                UTType *type = [UTType typeWithFilenameExtension:extension];
                if (!type) {
                    finishDialog(token, -1, nil);
                    return;
                }
                panel.allowedContentTypes = @[type];
                panel.allowsOtherFileTypes = NO;
            }
            // Set the extension-free suggestion after installing the
            // required content type, so the system adds its suffix once.
            if (kind == 0) panel.nameFieldStringValue = filename;
            activeDialogWindow = panel;
            watchDialogEnd(token, parent, panel);
            [panel beginSheetModalForWindow:parent completionHandler:^(NSModalResponse response) {
                NSString *path = response == NSModalResponseOK && panel.URL.isFileURL ? panel.URL.path : nil;
                if (response == NSModalResponseOK && path.length == 0) {
                    finishDialog(token, -1, nil);
                } else {
                    finishDialog(token, path ? 1 : 0, path);
                }
            }];
        });
    }
}
