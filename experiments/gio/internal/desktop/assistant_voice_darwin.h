#ifndef NESTWORTH_ASSISTANT_VOICE_DARWIN_H
#define NESTWORTH_ASSISTANT_VOICE_DARWIN_H
#include <stdint.h>
#include <stddef.h>
uintptr_t nestworthVoiceCreate(void);
int nestworthVoiceState(uintptr_t handle);
void nestworthVoiceStop(uintptr_t handle);
void nestworthVoiceCancel(uintptr_t handle);
size_t nestworthVoiceSize(uintptr_t handle);
int nestworthVoiceDuration(uintptr_t handle);
size_t nestworthVoiceCopy(uintptr_t handle, void *data, size_t size);
void nestworthVoiceRelease(uintptr_t handle);
#endif
