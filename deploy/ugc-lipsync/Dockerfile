FROM python:3.11-slim-bookworm
RUN apt-get -o Acquire::Retries=5 update && \
    for attempt in 1 2 3 4 5; do \
      if apt-get -o Acquire::Retries=3 install -y --no-install-recommends ffmpeg util-linux libglib2.0-0 ca-certificates; then \
        rm -rf /var/lib/apt/lists/*; exit 0; \
      fi; \
      sleep 2; \
    done; exit 1
RUN pip install --no-cache-dir torch==2.7.1 --index-url https://download.pytorch.org/whl/cpu
RUN pip install --no-cache-dir diffusers==0.33.1 transformers==4.49.0 accelerate==1.6.0 huggingface-hub==0.30.2 safetensors==0.5.3 numpy==1.26.4 opencv-python-headless==4.11.0.86 soundfile==0.13.1 scipy==1.15.2
COPY musetalk_cpu.py /opt/orafo/musetalk_cpu.py
COPY runtime_manifest.py /opt/orafo/runtime_manifest.py
COPY MuseTalk-LICENSE /opt/orafo/MuseTalk-LICENSE
RUN python /opt/orafo/runtime_manifest.py --write /opt/orafo/musetalk_cpu.py.runtime.json
ENV HF_HUB_OFFLINE=1 TRANSFORMERS_OFFLINE=1 HF_HUB_DISABLE_TELEMETRY=1
USER 10001:10001
ENTRYPOINT ["python", "/opt/orafo/musetalk_cpu.py"]
