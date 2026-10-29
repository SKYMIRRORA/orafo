#!/usr/bin/env python3
"""ORAFO's bounded CPU adapter for the official MuseTalk 1.5 weights.

Neural inference: MuseTalk's pretrained audio-conditioned UNet, the official
Whisper tiny encoder and sd-vae-ft-mse. Face localisation uses OpenCV's CPU
frontal-face cascade and a feathered lower-face blend; this is a separate
adapter, not upstream's DWPose/BiSeNet preprocessing or a quality guarantee.
No network, subprocess, model downloading or arbitrary configuration execution.
"""
import argparse
import hashlib
import json
import math
import pathlib
import sys


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--models', required=True)
    parser.add_argument('--video')
    parser.add_argument('--audio')
    parser.add_argument('--output')
    parser.add_argument('--check', action='store_true')
    args = parser.parse_args()
    from runtime_manifest import fingerprint
    manifest = pathlib.Path(__file__ + '.runtime.json')
    if json.loads(manifest.read_text()) != fingerprint():
        raise RuntimeError('Installed Python packages changed since the frozen runtime manifest was built')
    import cv2
    import numpy as np
    import soundfile as sf
    import torch
    from diffusers import AutoencoderKL, UNet2DConditionModel
    from transformers import WhisperFeatureExtractor, WhisperModel
    from accelerate import init_empty_weights
    cv2.setNumThreads(1)
    torch.set_num_threads(2)
    torch.set_num_interop_threads(1)
    torch.manual_seed(0)
    root = pathlib.Path(args.models).resolve(strict=True)
    # Only locally frozen files are ever loaded. weights_only disallows pickle
    # object construction and mmap avoids a second multi-gigabyte weight copy.
    conf = json.loads((root/'musetalk.json').read_text())
    with init_empty_weights():
        unet = UNet2DConditionModel(**conf)
    weights = torch.load(root/'unet.pth', map_location='cpu', weights_only=True, mmap=True)
    unet.load_state_dict(weights, assign=True)
    del weights
    unet.eval()
    vae = AutoencoderKL.from_pretrained(root/'vae', local_files_only=True, use_safetensors=False).eval()
    whisper = WhisperModel.from_pretrained(root/'whisper', local_files_only=True, use_safetensors=False).eval()
    extractor = WhisperFeatureExtractor.from_pretrained(root/'whisper', local_files_only=True)
    position = torch.arange(50, dtype=torch.float32).unsqueeze(1)
    div = torch.exp(torch.arange(0,384,2,dtype=torch.float32)*(-math.log(10000)/384))
    pe = torch.zeros((1,50,384))
    pe[0,:,0::2] = torch.sin(position*div)
    pe[0,:,1::2] = torch.cos(position*div)

    @torch.inference_mode()
    def predict(crop, audio):
        image = torch.from_numpy(cv2.cvtColor(crop,cv2.COLOR_BGR2RGB).copy()).permute(2,0,1).unsqueeze(0).float()/255
        masked = image.clone()
        masked[:,:,128:,:] = 0
        # Match official VAE normalisation and latent concatenation order.
        left = vae.encode(masked*2-1).latent_dist.sample()*vae.config.scaling_factor
        right = vae.encode(image*2-1).latent_dist.sample()*vae.config.scaling_factor
        latent = unet(torch.cat([left,right],1),torch.tensor([0]),encoder_hidden_states=audio+pe).sample
        decoded = vae.decode(latent/vae.config.scaling_factor).sample
        if not torch.isfinite(latent).all() or not torch.isfinite(decoded).all():
            raise ValueError('Neural model returned non-finite pixels')
        decoded = ((decoded/2+.5).clamp(0,1)[0].permute(1,2,0).numpy()*255).round().astype('uint8')
        return cv2.cvtColor(decoded,cv2.COLOR_RGB2BGR)

    if args.check:
        # This really exercises all three neural networks, not --help/import.
        with torch.inference_mode():
            features=extractor(np.zeros(16000,dtype=np.float32),sampling_rate=16000,return_tensors='pt').input_features
            hidden=torch.stack(whisper.encoder(features,output_hidden_states=True).hidden_states,dim=2)
            audio=hidden[:,:10].reshape(1,50,384)
            image=predict(np.full((256,256,3),127,dtype=np.uint8),audio)
        print(json.dumps({'engine':'musetalk-v15-cpu-opencv-v1','neuralCheck':True,'width':int(image.shape[1]),'height':int(image.shape[0]),'rgbSha256':hashlib.sha256(image.tobytes()).hexdigest(),'torch':torch.__version__}),flush=True)
        return
    if not all([args.video,args.audio,args.output]):
        parser.error('video, audio and output required')
    samples,sr=sf.read(args.audio,dtype='float32')
    if sr!=16000 or samples.ndim!=1 or len(samples)<1600 or len(samples)>160000:
        raise ValueError('Expected mono 16kHz WAV of 0.1 to 10 seconds')
    cap=cv2.VideoCapture(args.video,cv2.CAP_FFMPEG,[cv2.CAP_PROP_N_THREADS,1])
    fps=cap.get(cv2.CAP_PROP_FPS)
    count=int(cap.get(cv2.CAP_PROP_FRAME_COUNT))
    width=int(cap.get(cv2.CAP_PROP_FRAME_WIDTH));height=int(cap.get(cv2.CAP_PROP_FRAME_HEIGHT))
    if not cap.isOpened() or fps<1 or fps>30 or count<2 or count>300 or width*height>921600:
        raise ValueError('Unsupported video')
    with torch.inference_mode():
        features=extractor(samples,sampling_rate=16000,return_tensors='pt').input_features
        encoded=torch.stack(whisper.encoder(features,output_hidden_states=True).hidden_states,dim=2)
    length=max(1,math.floor(len(samples)/sr*50))
    encoded=encoded[:,:length]
    # Use the official 25fps-trained ten-step conditioning window: four zero
    # steps before the first token and twelve after the last. For other video
    # rates only the frame's 50Hz audio centre changes; increasing the padding
    # with low video fps would shift speech by up to seconds. Do not replicate
    # the first/last speech token as boundary padding.
    encoded=torch.cat([
        torch.zeros((1,4,5,384),dtype=encoded.dtype),
        encoded,
        torch.zeros((1,12,5,384),dtype=encoded.dtype)
    ],dim=1)
    cascade=cv2.CascadeClassifier(cv2.data.haarcascades+'haarcascade_frontalface_default.xml')
    writer=cv2.VideoWriter(args.output,cv2.VideoWriter_fourcc(*'mp4v'),fps,(width,height))
    if not writer.isOpened(): raise ValueError('Video writer unavailable')
    initial=None
    try:
        for index in range(count):
            ok,frame=cap.read()
            if not ok: raise ValueError('Incomplete source frames')
            boxes=cascade.detectMultiScale(cv2.cvtColor(frame,cv2.COLOR_BGR2GRAY),1.1,5,minSize=(64,64))
            if len(boxes)!=1: raise ValueError('A single frontal face is required in every frame')
            x,y,w,h=map(int,boxes[0])
            box=(x,y,x+w,y+h)
            if initial is None: initial=box
            ix=max(0,min(box[2],initial[2])-max(box[0],initial[0]));iy=max(0,min(box[3],initial[3])-max(box[1],initial[1]))
            intersection=ix*iy
            union=w*h+(initial[2]-initial[0])*(initial[3]-initial[1])-intersection
            if intersection/max(1,union)<.35: raise ValueError('Face left the original region; refusing a different subject')
            # The square remains within the original frame. Mouth/cheek detail
            # may change; the upper face is kept from the real original frame.
            crop=cv2.resize(frame[y:y+h,x:x+w],(256,256),interpolation=cv2.INTER_LANCZOS4)
            center=math.floor(index*50/fps)
            audio=encoded[:,center:center+10].reshape(1,50,384)
            result=predict(crop,audio)
            patch=cv2.resize(result,(w,h),interpolation=cv2.INTER_LANCZOS4)
            alpha=np.zeros((h,w),dtype=np.float32)
            cv2.ellipse(alpha,(w//2,int(h*.72)),(int(w*.43),int(h*.27)),0,0,360,1,-1)
            alpha=cv2.GaussianBlur(alpha,(0,0),max(1,w*.035))[:,:,None]
            frame[y:y+h,x:x+w]=np.clip(patch*alpha+frame[y:y+h,x:x+w]*(1-alpha),0,255).astype('uint8')
            writer.write(frame)
            print(json.dumps({'frame':index+1,'total':count}),flush=True)
    finally:
        writer.release();cap.release()
    print(json.dumps({'engine':'musetalk-v15-cpu-opencv-v1','frames':count,'width':width,'height':height,'fps':fps,'audioDriven':True}),flush=True)

if __name__=='__main__':
    try: main()
    except Exception as error:
        print(type(error).__name__+': '+str(error),file=sys.stderr,flush=True)
        raise
