# Trusted task-owned launcher ONLY, not a deployment/API recipe. The untrusted
# file is parsed inside the inner gVisor instance, never in this outer image.
FROM mcr.microsoft.com/playwright@sha256:06a9939e57531807f8d5fd76ce44b53165ffb7d7501d87ab10e285c20b1e971f AS node
RUN set -eu; mkdir /pdfrootfs; \
    for file in /usr/bin/node $(ldd /usr/bin/node | awk '{ for(i=1;i<=NF;i++) if($i ~ /^\//) print $i }'); do \
      cp -L --parents "$file" /pdfrootfs; done; \
    mkdir -p /pdfrootfs/opt/orafo /pdfrootfs/input /pdfrootfs/work /pdfrootfs/tmp /pdfrootfs/proc /pdfrootfs/dev /pdfrootfs/etc; \
    chmod 1777 /pdfrootfs/work /pdfrootfs/tmp; \
    printf 'sandbox:x:65532:65532:pdf:/work:/nonexistent\n' > /pdfrootfs/etc/passwd; \
    printf 'sandbox:x:65532:\n' > /pdfrootfs/etc/group
FROM orafo-sandbox-python-20261021:dev
LABEL orafo.owner="novel-pdf-probe-20261025" orafo.role="trusted-launcher-not-guest"
COPY --from=node /pdfrootfs /pdfrootfs
COPY pdfjs/legacy/build/pdf.mjs pdfjs/legacy/build/pdf.worker.mjs /pdfrootfs/opt/orafo/node_modules/pdfjs-dist/legacy/build/
COPY pdfjs/standard_fonts /pdfrootfs/opt/orafo/node_modules/pdfjs-dist/standard_fonts/
COPY pdfjs/LICENSE /pdfrootfs/opt/orafo/node_modules/pdfjs-dist/LICENSE
COPY pdftext.mjs resource-challenge.mjs /pdfrootfs/opt/orafo/
COPY runsc_probe.py /probe/runsc_probe.py
COPY fixtures/ /fixtures/
ENTRYPOINT ["python3", "/probe/runsc_probe.py"]
CMD []
