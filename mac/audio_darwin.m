// Core Audio (ADR 0005, 0010): tap do áudio reduzido a 4 bandas de energia. A análise roda na thread de IO
// (tempo real: sem alocação nem lock) e o Go só lê os átomos.
#import <Cocoa/Cocoa.h>
#import <CoreAudio/AudioHardware.h>
#import <CoreAudio/AudioHardwareTapping.h>
#import <CoreAudio/CATapDescription.h>
#include <math.h>
#include <stdatomic.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include "audio_darwin.h"

// Inclui os helpers do Spotify (com.spotify.client.helper...)
static NSString *const kSpotifyPrefix = @"com.spotify.client";

// Centro (Hz) de cada barra: grave, médio-grave, médio, agudo
static const float kBands[4] = {80, 350, 1500, 6000};
static const float kBandQ = 1;
static const float kAttack = 0.008f, kRelease = 0.06f;
// média recente: a barra mostra o quanto o som sobe/desce em relação a ela (batidas), não o volume absoluto
static const float kAverage = 0.8f;
static const float kPunchDb = 5;   // desvio da média que leva a barra do meio ao topo
static const float kPeakDecay = 3; // meia-vida do pico: trechos baixos encolhem as barras
static const float kRangeDb = 30;  // abaixo do pico, quanto até a barra zerar
static const float kSilence = 1e-4f; // ~-80 dBFS (tap sem permissão entrega zeros)

typedef struct {
	float b0, b2, a1, a2, z1, z2;
} Biquad;

typedef struct {
	AudioObjectID tap, device;
	AudioDeviceIOProcID proc;
	float rate;
	Biquad filters[4];
	float env[4], avg[4], peak[4];
	_Atomic float bands[4];
	_Atomic uint32_t heard;
} Tap;

// ---------- Propriedades de AudioObject ----------

static AudioObjectPropertyAddress address(AudioObjectPropertySelector selector) {
	return (AudioObjectPropertyAddress){selector, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain};
}

static bool get(AudioObjectID object, AudioObjectPropertySelector selector, void *value, UInt32 want) {
	AudioObjectPropertyAddress addr = address(selector);
	UInt32 size = want;
	return AudioObjectGetPropertyData(object, &addr, 0, NULL, &size, value) == noErr && size == want;
}

// propriedades CFString vêm retidas: o ARC assume a posse
static NSString *getString(AudioObjectID object, AudioObjectPropertySelector selector) {
	CFStringRef value = NULL;
	if (!get(object, selector, &value, sizeof value)) return nil;
	return CFBridgingRelease(value);
}

static NSArray<NSNumber *> *processes(void) {
	AudioObjectPropertyAddress addr = address(kAudioHardwarePropertyProcessObjectList);
	UInt32 size = 0;
	if (AudioObjectGetPropertyDataSize(kAudioObjectSystemObject, &addr, 0, NULL, &size) != noErr || size == 0) return @[];
	AudioObjectID *ids = malloc(size);
	NSMutableArray *out = [NSMutableArray array];
	if (ids && AudioObjectGetPropertyData(kAudioObjectSystemObject, &addr, 0, NULL, &size, ids) == noErr) {
		for (UInt32 i = 0; i < size / sizeof *ids; i++) [out addObject:@(ids[i])];
	}
	free(ids);
	return out;
}

char *dlOutputBundles(void) {
	@autoreleasepool {
		if (@available(macOS 14.2, *)) {
			NSMutableArray<NSString *> *bundles = [NSMutableArray array];
			for (NSNumber *p in processes()) {
				UInt32 running = 0;
				pid_t pid = 0;
				if (!get(p.unsignedIntValue, kAudioProcessPropertyIsRunningOutput, &running, sizeof running) || !running) continue;
				if (!get(p.unsignedIntValue, kAudioProcessPropertyPID, &pid, sizeof pid) || pid == getpid()) continue;
				[bundles addObject:getString(p.unsignedIntValue, kAudioProcessPropertyBundleID) ?: @""];
			}
			if (bundles.count) return strdup([bundles componentsJoinedByString:@"\n"].UTF8String);
		}
		return NULL;
	}
}

char *dlAppName(const char *bundleID) {
	@autoreleasepool {
		NSString *wanted = [NSString stringWithUTF8String:bundleID];
		if (!wanted.length) return NULL;
		NSURL *url = [NSWorkspace.sharedWorkspace URLForApplicationWithBundleIdentifier:wanted];
		if (!url) return NULL;
		NSString *name = [NSFileManager.defaultManager displayNameAtPath:url.path].stringByDeletingPathExtension;
		return strdup(name.UTF8String);
	}
}

// ---------- Análise ----------

// passa-banda RBJ (ganho 0 dB no centro), forma direta transposta II
static Biquad bandPass(float freq, float rate) {
	float w = 2 * (float)M_PI * fminf(freq, rate * 0.45f) / rate;
	float alpha = sinf(w) / (2 * kBandQ);
	float a0 = 1 + alpha;
	return (Biquad){alpha / a0, -alpha / a0, -2 * cosf(w) / a0, (1 - alpha) / a0, 0, 0};
}

static inline float run(Biquad *f, float x) {
	float y = f->b0 * x + f->z1;
	f->z1 = -f->a1 * y + f->z2;
	f->z2 = f->b2 * x - f->a2 * y;
	return y;
}

static inline float db(float ratio) { return 20 * log10f(fmaxf(ratio, 1e-6f)); }
static inline float unit(float v) { return fminf(fmaxf(v, 0), 1); }

static void analyze(Tap *t, const AudioBufferList *list) {
	UInt32 count = list->mNumberBuffers;
	if (!count || !list->mBuffers[0].mData) return;
	UInt32 first = list->mBuffers[0].mNumberChannels ?: 1;
	UInt32 frames = list->mBuffers[0].mDataByteSize / sizeof(float) / first;
	if (!frames) return;
	UInt32 channels = 0;
	for (UInt32 b = 0; b < count; b++) channels += list->mBuffers[b].mNumberChannels;
	float gain = 1.0f / (channels ?: 1);

	float energy[4] = {0};
	for (UInt32 n = 0; n < frames; n++) {
		// mixdown mono, intercalado ou não
		float x = 0;
		for (UInt32 b = 0; b < count; b++) {
			const AudioBuffer *buf = &list->mBuffers[b];
			UInt32 ch = buf->mNumberChannels;
			if (!buf->mData || (n + 1) * ch * sizeof(float) > buf->mDataByteSize) continue;
			for (UInt32 c = 0; c < ch; c++) x += ((const float *)buf->mData)[n * ch + c];
		}
		x *= gain;
		for (int i = 0; i < 4; i++) {
			float y = run(&t->filters[i], x);
			energy[i] += y * y;
		}
	}

	float dt = frames / t->rate;
	float attack = 1 - expf(-dt / kAttack), release = 1 - expf(-dt / kRelease);
	float smooth = 1 - expf(-dt / kAverage), decay = powf(0.5f, dt / kPeakDecay);
	bool heard = false;
	for (int i = 0; i < 4; i++) {
		float rms = sqrtf(energy[i] / frames);
		float env = t->env[i] += (rms - t->env[i]) * (rms > t->env[i] ? attack : release);
		float avg = t->avg[i] = fmaxf(t->avg[i] + (env - t->avg[i]) * smooth, kSilence);
		float peak = t->peak[i] = fmaxf(fmaxf(t->peak[i] * decay, env), kSilence);
		heard |= env > kSilence;
		// batida: meio da barra = na média; loudness: encolhe tudo em trecho baixo
		float punch = unit(0.5f + db(env / avg) / (2 * kPunchDb));
		float loud = unit(1 + db(avg / peak) / kRangeDb);
		atomic_store_explicit(&t->bands[i], env > kSilence ? punch * loud : 0, memory_order_relaxed);
	}
	if (heard) atomic_fetch_add_explicit(&t->heard, 1, memory_order_relaxed);
}

static OSStatus ioProc(AudioObjectID device, const AudioTimeStamp *now, const AudioBufferList *input,
                       const AudioTimeStamp *inputTime, AudioBufferList *output, const AudioTimeStamp *outputTime, void *client) {
	analyze(client, input);
	return noErr;
}

// ---------- Tap ----------

void dlTapStop(void *handle) {
	Tap *t = handle;
	if (t->proc) {
		// síncrono: depois disso o ioProc não roda mais
		AudioDeviceStop(t->device, t->proc);
		AudioDeviceDestroyIOProcID(t->device, t->proc);
	}
	if (t->device) AudioHardwareDestroyAggregateDevice(t->device);
	if (@available(macOS 14.2, *)) {
		if (t->tap) AudioHardwareDestroyProcessTap(t->tap);
	}
	free(t);
}

void *dlTapStart(bool system) {
	@autoreleasepool {
		if (@available(macOS 14.2, *)) {
			// por nome: a referência direta à classe impediria o app de abrir em macOS antigo
			Class description = NSClassFromString(@"CATapDescription");
			CATapDescription *desc;
			if (system) {
				desc = [[description alloc] initStereoGlobalTapButExcludeProcesses:@[]];
			} else {
				NSMutableArray<NSNumber *> *spotify = [NSMutableArray array];
				for (NSNumber *p in processes()) {
					if ([getString(p.unsignedIntValue, kAudioProcessPropertyBundleID) hasPrefix:kSpotifyPrefix]) [spotify addObject:p];
				}
				if (!spotify.count) return NULL;
				desc = [[description alloc] initStereoMixdownOfProcesses:spotify];
			}
			desc.privateTap = YES;
			desc.muteBehavior = CATapUnmuted;

			Tap *t = calloc(1, sizeof *t);
			if (!t) return NULL;
			AudioObjectID output = 0;
			AudioStreamBasicDescription format = {0};
			if (AudioHardwareCreateProcessTap(desc, &t->tap) != noErr || !t->tap ||
			    !get(kAudioObjectSystemObject, kAudioHardwarePropertyDefaultOutputDevice, &output, sizeof output) ||
			    !get(t->tap, kAudioTapPropertyFormat, &format, sizeof format)) {
				dlTapStop(t);
				return NULL;
			}
			NSString *outputUID = getString(output, kAudioDevicePropertyDeviceUID);
			bool float32 = format.mFormatID == kAudioFormatLinearPCM && (format.mFormatFlags & kAudioFormatFlagIsFloat) &&
			               format.mBitsPerChannel == 32;
			if (!outputUID || !float32 || format.mSampleRate <= 0) {
				dlTapStop(t);
				return NULL;
			}

			NSDictionary *aggregate = @{
				@kAudioAggregateDeviceNameKey : @"Dynamic Lite Equalizer",
				@kAudioAggregateDeviceUIDKey : [desc.UUID.UUIDString stringByAppendingString:@"-agg"],
				@kAudioAggregateDeviceMainSubDeviceKey : outputUID,
				@kAudioAggregateDeviceIsPrivateKey : @YES,
				@kAudioAggregateDeviceIsStackedKey : @NO,
				@kAudioAggregateDeviceTapAutoStartKey : @YES,
				@kAudioAggregateDeviceSubDeviceListKey : @[ @{@kAudioSubDeviceUIDKey : outputUID} ],
				@kAudioAggregateDeviceTapListKey : @[ @{@kAudioSubTapUIDKey : desc.UUID.UUIDString, @kAudioSubTapDriftCompensationKey : @YES} ],
			};
			t->rate = format.mSampleRate;
			for (int i = 0; i < 4; i++) {
				t->filters[i] = bandPass(kBands[i], t->rate);
				t->avg[i] = t->peak[i] = kSilence;
			}
			if (AudioHardwareCreateAggregateDevice((__bridge CFDictionaryRef)aggregate, &t->device) != noErr ||
			    AudioDeviceCreateIOProcID(t->device, ioProc, t, &t->proc) != noErr || !t->proc ||
			    AudioDeviceStart(t->device, t->proc) != noErr) {
				dlTapStop(t);
				return NULL;
			}
			return t;
		}
		return NULL;
	}
}

uint32_t dlTapLevels(void *handle, float out[4]) {
	Tap *t = handle;
	for (int i = 0; i < 4; i++) out[i] = atomic_load_explicit(&t->bands[i], memory_order_relaxed);
	return atomic_load_explicit(&t->heard, memory_order_relaxed);
}
