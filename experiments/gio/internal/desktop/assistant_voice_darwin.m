//go:build darwin && !ios && cgo

#import <AVFoundation/AVFoundation.h>
#import <Foundation/Foundation.h>
#include <math.h>
#include <string.h>
#include "assistant_voice_darwin.h"

// A memory-only mono 16 kHz WAV. 120 seconds occupies 3.84 MiB, comfortably
// below the shared runtime's 8 MiB cap. Never write a recording to disk.
static const NSUInteger sampleLimit = 16000 * 120;
enum VoiceState { VoicePermission, VoiceRecording, VoiceReady, VoiceFailed, VoiceCancelled, VoiceStopping };

@interface NWVoiceCapture : NSObject
@property(nonatomic,strong) dispatch_queue_t queue;
@property(nonatomic,strong) NSLock *lock;
@property(nonatomic,strong) AVAudioEngine *engine;
@property(nonatomic,strong) NSMutableData *pcm;
@property(nonatomic,strong) NSMutableData *wav;
@property(nonatomic) enum VoiceState state;
@property(nonatomic) BOOL tapped;
@property(nonatomic) double phase;
@property(nonatomic) double accumulator;
@property(nonatomic) NSUInteger accumulated;
@property(nonatomic) NSUInteger samples;
-(void)begin;
-(void)afterPermission:(BOOL)granted;
-(void)append:(AVAudioPCMBuffer *)buffer rate:(double)rate;
-(void)finish;
-(void)fail;
-(void)removeTap;
-(void)wipe:(NSMutableData *)data;
-(void)stop;
-(void)cancel;
@end

static void setLE32(uint8_t *data, uint32_t n) {
    for(int i=0;i<4;i++) data[i]=(uint8_t)(n>>(8*i));
}
static void setLE16(uint8_t *data, uint16_t n) {
    data[0]=(uint8_t)n; data[1]=(uint8_t)(n>>8);
}

@implementation NWVoiceCapture
-(instancetype)init {
    self=[super init];
    if(self){
        _queue=dispatch_queue_create("nestworth.voice.capture", DISPATCH_QUEUE_SERIAL);
        _lock=[NSLock new]; _pcm=[NSMutableData new]; _state=VoicePermission;
    }
    return self;
}
-(void)begin {
    __weak NWVoiceCapture *weakSelf=self;
    AVAuthorizationStatus auth=[AVCaptureDevice authorizationStatusForMediaType:AVMediaTypeAudio];
    if(auth==AVAuthorizationStatusNotDetermined){
        dispatch_async(dispatch_get_main_queue(), ^{
            NWVoiceCapture *live=weakSelf;
            if(!live) return;
            [live.lock lock];BOOL needed=live.state==VoicePermission;[live.lock unlock];
            if(!needed) return;
            [AVCaptureDevice requestAccessForMediaType:AVMediaTypeAudio completionHandler:^(BOOL granted){
                NWVoiceCapture *s=weakSelf;
                if(s) dispatch_async(s.queue, ^{[s afterPermission:granted];});
            }];
        });
    }else{
        dispatch_async(self.queue, ^{[self afterPermission:auth==AVAuthorizationStatusAuthorized];});
    }
}
-(void)afterPermission:(BOOL)granted {
    [self.lock lock];
    if(self.state!=VoicePermission){[self.lock unlock]; return;}
    if(!granted){self.state=VoiceFailed;[self.lock unlock];return;}
    [self.lock unlock];
    // All engine installation/removal happens on the same serial queue. Late
    // permission grants observe cancelled state and never install a tap.
    @try {
        self.engine=[AVAudioEngine new];
        AVAudioInputNode *node=self.engine.inputNode;
        AVAudioFormat *format=[node outputFormatForBus:0];
        double rate=format.sampleRate;
        if(rate<16000 || format.channelCount==0 || format.commonFormat!=AVAudioPCMFormatFloat32 || format.isInterleaved){[self fail];return;}
        __weak NWVoiceCapture *weakSelf=self;
        [node installTapOnBus:0 bufferSize:2048 format:format block:^(AVAudioPCMBuffer *buffer, AVAudioTime *when){
            NWVoiceCapture *capture=weakSelf;
            if(capture) [capture append:buffer rate:rate];
        }];
        self.tapped=YES;
        [self.lock lock];self.state=VoiceRecording;[self.lock unlock];
        [self.engine prepare];
        NSError *error=nil;
        if(![self.engine startAndReturnError:&error]) [self fail];
    } @catch(NSException *exception){[self fail];}
}
-(void)append:(AVAudioPCMBuffer *)buffer rate:(double)rate {
    float * const *channels=buffer.floatChannelData;
    if(channels==NULL) return;
    BOOL full=NO;
    [self.lock lock];
    if(self.state!=VoiceRecording){[self.lock unlock];return;}
    // Average samples before downsampling; no separate device/provider DSP.
    double stride=16000.0/rate;
    for(AVAudioFrameCount frame=0;frame<buffer.frameLength;frame++){
        double sample=0;
        for(AVAudioChannelCount channel=0;channel<buffer.format.channelCount;channel++) sample+=channels[channel][frame];
        sample/=buffer.format.channelCount;
        if(!isfinite(sample)) sample=0;
        self.accumulator+=sample; self.accumulated++; self.phase+=stride;
        if(self.phase>=1.0){
            double value=self.accumulator/(double)self.accumulated;
            int16_t quantized=(int16_t)lrint(fmax(-1.0,fmin(1.0,value))*32767.0);
            uint8_t bytes[2]; setLE16(bytes,(uint16_t)quantized);
            [self.pcm appendBytes:bytes length:2];self.samples++;
            self.phase-=1.0;self.accumulator=0;self.accumulated=0;
            if(self.samples>=sampleLimit){full=YES;break;}
        }
    }
    if(full) self.state=VoiceStopping;
    [self.lock unlock];
    if(full) dispatch_async(self.queue, ^{[self finish];});
}
-(void)removeTap {
    @try{
        [self.engine stop];
        if(self.tapped){[self.engine.inputNode removeTapOnBus:0]; self.tapped=NO;}
    }@catch(NSException *exception){self.tapped=NO;}
    self.engine=nil;
}
-(void)wipe:(NSMutableData *)data {
    if(data.length) memset(data.mutableBytes,0,data.length);
    [data setLength:0];
}
-(void)fail {
    [self.lock lock];self.state=VoiceFailed;[self wipe:self.pcm];[self.lock unlock];
    [self removeTap];
}
-(void)finish {
    [self.lock lock];
    if(self.state!=VoiceStopping && self.state!=VoiceRecording){[self.lock unlock];return;}
    self.state=VoiceStopping;
    [self.lock unlock];
    [self removeTap]; // Release recording input before exposing audio.
    [self.lock lock];
    if(self.samples<16000 || self.samples>sampleLimit){self.state=VoiceFailed;[self wipe:self.pcm];[self.lock unlock];return;}
    uint8_t header[44]={0};
    memcpy(header,"RIFF",4);setLE32(header+4,(uint32_t)(36+self.pcm.length));memcpy(header+8,"WAVEfmt ",8);
    setLE32(header+16,16);setLE16(header+20,1);setLE16(header+22,1);setLE32(header+24,16000);setLE32(header+28,32000);setLE16(header+32,2);setLE16(header+34,16);
    memcpy(header+36,"data",4);setLE32(header+40,(uint32_t)self.pcm.length);
    self.wav=[NSMutableData dataWithBytes:header length:sizeof(header)];
    [self.wav appendData:self.pcm];[self wipe:self.pcm];self.state=VoiceReady;
    [self.lock unlock];
}
-(void)stop {dispatch_sync(self.queue, ^{[self finish];});}
-(void)cancel {
    dispatch_sync(self.queue, ^{
        [self.lock lock]; self.state=VoiceCancelled;[self wipe:self.pcm];[self wipe:self.wav];[self.lock unlock];
        [self removeTap];
    });
}
@end

static NWVoiceCapture *getVoice(uintptr_t handle){return (__bridge NWVoiceCapture *)(void *)handle;}
uintptr_t nestworthVoiceCreate(void){NWVoiceCapture *rec=[NWVoiceCapture new];[rec begin];return (uintptr_t)CFBridgingRetain(rec);}
int nestworthVoiceState(uintptr_t handle){NWVoiceCapture *rec=getVoice(handle);[rec.lock lock];int state=rec.state;[rec.lock unlock];return state;}
void nestworthVoiceStop(uintptr_t handle){[getVoice(handle) stop];}
void nestworthVoiceCancel(uintptr_t handle){[getVoice(handle) cancel];}
size_t nestworthVoiceSize(uintptr_t handle){NWVoiceCapture *rec=getVoice(handle);[rec.lock lock];size_t length=rec.state==VoiceReady?rec.wav.length:0;[rec.lock unlock];return length;}
int nestworthVoiceDuration(uintptr_t handle){NWVoiceCapture *rec=getVoice(handle);[rec.lock lock];int duration=(int)(rec.samples*1000/16000);[rec.lock unlock];return duration;}
size_t nestworthVoiceCopy(uintptr_t handle,void *data,size_t size){NWVoiceCapture *rec=getVoice(handle);[rec.lock lock];size_t copied=0;if(rec.state==VoiceReady && size==rec.wav.length){memcpy(data,rec.wav.bytes,size);copied=size;}[rec.lock unlock];return copied;}
void nestworthVoiceRelease(uintptr_t handle){NWVoiceCapture *rec=CFBridgingRelease((void *)handle);[rec cancel];}
