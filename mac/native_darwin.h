#include <stdbool.h>

typedef struct {
	double x, y, w, h;
	double notchW, notchH;
	bool hasNotch, ok;
} Geometry;

void dlConfigureWindow(void *window);
void dlSetSpacesBehavior(void *window, bool allSpaces, bool hideInMissionControl);
void dlPlaceWindow(void *window, double x, double y, double w, double h);
Geometry dlTargetScreen(const char *display);
char *dlScreenNames(void); // nomes separados por '\n'; liberar com free
void dlMouseLocation(double *x, double *y);
bool dlLeftButtonDown(void);
bool dlIsAppRunning(const char *bundleID);
void dlActivateApp(void);
void dlHaptic(void);
void dlObserve(void);

typedef struct {
	double width, height, radius, ear;
} IslandShape;

bool dlGlassSupported(void);
void dlSetGlass(void *window, const IslandShape *target, IslandShape rest);


int dlCalendarAccess(void);
void dlCalendarRequestAccess(void);
char *dlCalendarEvents(long long start, long long end); // JSON; liberar com free

char *dlClipboardFiles(void); // caminhos separados por '\n'; liberar com free
bool dlClipboardPNG(const char *path);

long long dlClipboardCount(void);
void *dlClipboardImage(int maxDim, size_t *len); // PNG da imagem copiada (lado maior limitado a maxDim); NULL sem imagem ou se sigiloso; liberar com free
long long dlClipboardSetPNG(const void *data, size_t len); // põe o PNG na área de transferência; devolve o novo contador
char *dlClipboardText(void); // NULL sem texto ou se sigiloso; liberar com free

char *dlNotifications(const char *path, long long after); // JSON; NULL se não abriu; liberar com free

char *dlLocate(void); // JSON {lat,lon,name} ou {error}; bloqueia; liberar com free
