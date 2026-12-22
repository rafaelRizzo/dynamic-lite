// Liquid Glass (ADR 0004): NSGlassEffectView atrás do webview, recortado por uma máscara com a forma da Island.
#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#include "native_darwin.h"

// quanto o vidro passa do topo da janela: a borda especular fica fora da tela
static const double kOverscan = 40;
// mesma mola do React (Motion): o vidro e o conteúdo andam juntos
static const double kStiffness = 560, kDamping = 31, kMass = 0.9;

static NSView *glassView;
// tamanho já aplicado: refazer o frame à toa (a cada troca de aba) faz o vidro reamostrar o fundo e piscar preto
static double appliedW, appliedH;
static CAShapeLayer *glassMask;
// invalida o "esconder ao terminar" se um novo show começar no meio da animação
static unsigned long generation;

bool dlGlassSupported(void) { return NSClassFromString(@"NSGlassEffectView") != nil; }

// contorno da Island (Ears côncavas + cantos inferiores), y pra cima; sempre a mesma sequência de elementos
// pra o Core Animation interpolar entre formas
static CGPathRef islandPath(IslandShape s, double viewW, double viewH) CF_RETURNS_RETAINED {
	double cx = viewW / 2, l = cx - s.width / 2, r = cx + s.width / 2;
	double bottom = fmax(s.height, 0), e = fmax(s.ear, 0);
	double rad = fmax(fmin(fmin(s.radius, s.height / 2), s.width / 2), 0);
#define Y(v) (viewH - (v))
	CGMutablePathRef p = CGPathCreateMutable();
	CGPathMoveToPoint(p, NULL, l - e, Y(0));
	CGPathAddLineToPoint(p, NULL, r + e, Y(0));
	CGPathAddQuadCurveToPoint(p, NULL, r, Y(0), r, Y(e));
	CGPathAddLineToPoint(p, NULL, r, Y(bottom - rad));
	CGPathAddQuadCurveToPoint(p, NULL, r, Y(bottom), r - rad, Y(bottom));
	CGPathAddLineToPoint(p, NULL, l + rad, Y(bottom));
	CGPathAddQuadCurveToPoint(p, NULL, l, Y(bottom), l, Y(bottom - rad));
	CGPathAddLineToPoint(p, NULL, l, Y(e));
	CGPathAddQuadCurveToPoint(p, NULL, l, Y(0), l - e, Y(0));
	CGPathCloseSubpath(p);
#undef Y
	return p;
}

// morph com mola a partir de onde a máscara está agora (mesmo no meio de outra animação)
static void morph(CGPathRef to) {
	CGPathRef from = ((CAShapeLayer *)glassMask.presentationLayer).path ?: glassMask.path;
	CGPathRetain(from);
	[CATransaction begin];
	[CATransaction setDisableActions:YES];
	glassMask.path = to;
	if (from) {
		CASpringAnimation *spring = [CASpringAnimation animationWithKeyPath:@"path"];
		spring.stiffness = kStiffness;
		spring.damping = kDamping;
		spring.mass = kMass;
		spring.fromValue = (__bridge id)from;
		spring.toValue = (__bridge id)to;
		spring.duration = spring.settlingDuration;
		[glassMask addAnimation:spring forKey:@"morph"];
	}
	[CATransaction commit];
	CGPathRelease(from);
}

static void fade(double alpha, double duration, float c1, float c2, float c3, float c4, void (^done)(void)) {
	[NSAnimationContext runAnimationGroup:^(NSAnimationContext *ctx) {
		ctx.duration = duration;
		ctx.timingFunction = [CAMediaTimingFunction functionWithControlPoints:c1:c2:c3:c4];
		glassView.animator.alphaValue = alpha;
	} completionHandler:done];
}

// target NULL recolhe o vidro de volta pra `rest` (Compact/Idle) e esconde. Só na main thread.
void dlSetGlass(void *window, const IslandShape *target, IslandShape rest) {
	if (@available(macOS 26.0, *)) {
		NSView *content = ((__bridge NSWindow *)window).contentView;
		if (!content) return;
		double w = content.bounds.size.width, h = content.bounds.size.height;

		if (!glassView) {
			NSGlassEffectView *view = [[NSGlassEffectView alloc] init];
			view.style = NSGlassEffectViewStyleRegular;
			// escurece o vidro pra texto branco ler bem sobre fundos claros
			view.tintColor = [NSColor colorWithWhite:0 alpha:0.35];
			// o vidro adapta o brilho ao que está atrás (claro no conteúdo, escuro na barra de menus): travado no escuro ele não pisca
			view.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
			view.cornerRadius = 0;
			view.wantsLayer = YES;
			view.hidden = YES;
			view.alphaValue = 0;
			[content addSubview:view positioned:NSWindowBelow relativeTo:nil];
			glassMask = [CAShapeLayer layer];
			view.layer.mask = glassMask;
			glassView = view;
		}

		// o vidro cobre a janela toda e passa do topo; quem dá a forma é a máscara, que usa `h` como topo
		if (w != appliedW || h != appliedH) {
			appliedW = w;
			appliedH = h;
			glassView.frame = NSMakeRect(0, content.isFlipped ? -kOverscan : 0, w, h + kOverscan);
			[CATransaction begin];
			[CATransaction setDisableActions:YES];
			glassMask.frame = CGRectMake(0, 0, w, h + kOverscan);
			[CATransaction commit];
		}

		unsigned long mine = ++generation;
		CGPathRef restPath = islandPath(rest, w, h);
		if (target) {
			if (glassView.hidden) {
				[CATransaction begin];
				[CATransaction setDisableActions:YES];
				glassMask.path = restPath;
				[CATransaction commit];
				glassView.hidden = NO;
			}
			CGPathRef path = islandPath(*target, w, h);
			morph(path);
			CGPathRelease(path);
			if (glassView.alphaValue != 1) fade(1, 0.14, 0.2, 0, 0.2, 1, nil);
		} else if (!glassView.hidden) {
			morph(restPath);
			fade(0, 0.3, 0.6, 0, 0.8, 1, ^{
				if (generation == mine) glassView.hidden = YES;
			});
		}
		CGPathRelease(restPath);
	}
}
