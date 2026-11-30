#include <stdint.h>

typedef enum {
    MenuApp, MenuAbout, MenuServices, MenuHide, MenuHideOthers, MenuShowAll, MenuQuit,
    MenuFile, MenuClose, MenuEdit, MenuUndo, MenuRedo, MenuCut, MenuCopy, MenuPaste,
    MenuPasteStyle, MenuDelete, MenuSelectAll, MenuSpeech, MenuStartSpeech, MenuStopSpeech,
    MenuView, MenuFullscreen, MenuWindow, MenuMinimize, MenuZoom, MenuFront, MenuHelp,
    MenuLearnMore, MenuLabelCount
} MenuLabel;

void nestworthPrepareNativeApplication(void);
void nestworthPublishNativeMenu(const char *labels, const char *name, const char *version,
                               const char *build, const char *credits);
void nestworthAttachNativeMenu(uint64_t token, uintptr_t viewRef);
void nestworthDetachNativeMenu(uint64_t token);
void nestworthRequestNativeClose(uint64_t token);
// All dialog arguments are copied into NSStrings before returning to Go.
void nestworthPromptNativeDialog(uintptr_t token, int kind, const char *title,
                                const char *message, const char *file, const char *ext,
                                const char *accept, const char *cancel);
