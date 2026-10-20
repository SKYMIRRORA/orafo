# Fixed caption fonts

The application embeds two **SIL Open Font License 1.1** font derivatives. The complete upstream licenses and copyright notices are in `assets/OFL-NotoSansSC.txt` and `assets/OFL-NotoSerifSC.txt`.

- Upstream: [Google Fonts Noto Sans SC](https://github.com/google/fonts/tree/main/ofl/notosanssc) and [Noto Serif SC](https://github.com/google/fonts/tree/main/ofl/notoserifsc).
- Both are instantiated at weight 400 with fontTools. Internal family and PostScript names are renamed to **ORAFO Caption Sans v1** / **ORAFO Caption Serif v1** to prevent accidental system-font selection.
- `assets/manifest.json` records upstream and derivative SHA256, modification, fontTools version, supported Unicode ranges and license. Files are checked by SHA256 before use, including an optional explicit `ORAFO_CAPTION_FONTS_DIR` deployment override. Missing or changed files fail clearly.
- `scripts/build-caption-fonts.py` is the offline build step. It expects upstream variable-font inputs in `.local/caption-font-inputs/`. Runtime performs no font download, installation, or update. A future derivative requires a deliberate version and manifest update.
- FFmpeg/libass uses the same embedded files for transparent preview and formal video. Unsupported Unicode code points fail before render; system font fallback does not claim equivalence. Complex-script shaping and all-language coverage remain outside current acceptance.

Font em size is an output-space parameter; actual glyph ink height differs according to the font metrics. Pixel bounds are measured from real rendered alpha including outline.
