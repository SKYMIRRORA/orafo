# PDF import isolation probe — not a product import path

R-1020-08 / unfinished task 12. This CLI creates self-generated PDF fixtures,
builds a task-owned trusted launcher and runs each file in a fresh **inner
gVisor** instance. It creates no API, worker, database, model request, Asset,
NovelSource, origin schema or save command. Every result explicitly has
`productionEligible: false`.

Install this isolated tool's locked dependency from **this directory**:

```powershell
npm ci --ignore-scripts --omit=optional --no-audit --no-fund
```

From the repository root, supply a new evidence directory:

```powershell
node tools/novel-pdf-probe/run-probe.mjs .local/novel-pdf/my-new-probe
```

Requires the already audited task-local `orafo-sandbox-python-20261021:dev`
image with exact ID checked in the script and the pinned Playwright dependency
image. This tool does not install/register a Docker runtime or start an old
launcher/service. Its new outer container is privileged **trusted test code**,
with private cgroup/PID namespaces, no ports, network `none` and zero host
binds. The host validates that exact container before starting it. No Docker
socket enters either container. The outer container is removed at the end;
private evidence and build image identities remain.

The inner root contains only fixed Node, resolved ELF libraries, the pinned
PDF.js legacy main/worker, bundled fonts with their licenses, two fixed helper
files and minimal identity files. Its source/rootfs hashes are recorded.
Runtime user is 65532, capabilities empty, root/input read-only, network none;
scratch is bounded tmpfs. Actual limits are 384 MiB, swap zero, one-core quota,
64 PIDs, CPU rlimit 1 second, independent cleanup-only wall watchdog 2.5 seconds.
That leaves room for cleanup in a future 3-second HTTP budget; **no such HTTP
integration is implemented or qualified here**. Cancellation and parent death
kill/delete only the original exact runsc identity and require a fresh local
runtime-absence proof before a result is parsed. No fallback executes a PDF on
the host or under ordinary runc.

PDF.js 6.4.299 is pinned by npm SRI, Apache-2.0, with optional native canvas
omitted. The generic build actually failed on the fixed Node 24.21.0 image
(`hashOriginal.toHex is not a function`); the official legacy build runs pure
text without a fake DOMMatrix/toHex. Rendering capability advisories before any
file bytes are recorded separately. All subsequent console diagnostics,
including `info`, enter a bounded hash sink and reject that whole candidate.
Unembedded standard fonts caused a real font-substitution diagnostic, so the
synthetic positive embeds the package's licensed Type1C font; its license and
fingerprint accompany the local generated PDFs. This is ASCII fixture evidence,
not Chinese-book/font compatibility or visual equivalence.

The prototype applies recognized catalog/metadata/annotation/layer checks,
known optimized operator gates, text-mode/font checks and conservative geometry
bounds. Empty/image/scan-like, form, JavaScript, layer, rotation, hidden text,
hidden/unknown annotation, vector-path, two-column and unknown-operator samples
are rejected. Whitespace/text are PDF.js extraction/reconstruction, not original
PDF byte or layout fidelity.

**The important failing qualification remains deliberate and executable:** an
unknown Catalog key is silently ignored by the library and produces the same
text as the simple fixture with no document diagnostic. Public APIs and an
optimized operator list do not close the raw PDF grammar. The verifier expects
that counterexample as a successful *technical observation*, not successful
product admission. No regular PDF selector/preview/save is enabled. A complete
bounded raw xref/object/content subset (including unknown keys/operators and
font/resource semantics), a fixed production sandbox profile, the existing
cookie/CSRF/fresh scope gates and the closed page-origin/UI/CAS chain are still
required. Encryption/DRM, Type3/complex fonts and real long Chinese books have
not been qualified by these synthetic tests.

Official references:

- [Pinned Mozilla release](https://github.com/mozilla/pdf.js/releases/tag/v6.4.299)
- [PDF.js API source](https://github.com/mozilla/pdf.js/blob/v6.4.299/src/display/api.js)
- [Raw unknown-command handling](https://github.com/mozilla/pdf.js/blob/v6.4.299/src/core/evaluator.js)
- [gVisor deployment/security boundary](https://gvisor.dev/docs/architecture_guide/intro/)
- [gVisor cgroup implementation](https://github.com/google/gvisor/blob/release-20261012.0/runsc/cgroup/cgroup.go)
