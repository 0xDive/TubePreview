# Research references

The initial implementation uses source-derived patterns as hypotheses, not a claim of live verification.

- https://github.com/kejilion/KPanel/blob/f105719e479ccf0c04e6a690cc7bb3ee737f1180/internal/panel/tutorial_metadata.go — English localized full URLs in watch HTML.
- https://github.com/ajayyy/DeArrow/blob/ba661e26f2e382a12a72803ee1b2422334c8890b/src/submission/SubmissionComponent.tsx — mqdefault_custom_1 as an alternative marker.
- https://github.com/yt-dlp/yt-dlp/issues/11174 — observed numbered CDN URLs and signature parameters.
- https://github.com/zpix1/yt-anti-translate — locale context and original metadata.
- https://github.com/ianebeckett/aleph/blob/7b4ae34076e01902f698b22dceb4b608bdaad7b0/docs/design.md — title/thumbnail observations and variant-marker limitations.
- https://github.com/dantedelao89/reels-ig-competencia/blob/b2360bc82779c636ee8997069cf8f5a7870afc00/src/youtubeVariants.js — card observations in channel feed; not an implementation to copy wholesale.
- https://github.com/LowganDev/PlaytubePS4/blob/a032d8ee66ae98bef399ec42a667f99386dcc6e2/src/youtube/parse.hpp — signed localized URLs.
- https://github.com/LuanRT/YouTube.js — internal client research.
- https://developers.google.com/youtube/v3/docs/videos — public API metadata schema.
- https://support.google.com/youtube/answer/13338784 — multilingual features.

Suggested historical candidates: Qtl8lJwbd4g, yhB3BgJyGl8, a08FsiUbXqI, u8s6Jkl3Mog. Availability may have changed. Use the web diagnostic tab for permitted real tests; no throwaway console program. Record negative and refused checks distinctly. Do not fabricate signatures or evade limitations.

The gallery redesign used [unslop](https://github.com/heydamir/unslop) by Damir Sokolovsky for the interface review.

## Public metadata and thumbnail discovery, December 2026

| Goal | Source evidence | TubePreview decision |
| --- | --- | --- |
| Displayed title and description | [NewPipeExtractor](https://github.com/TeamNewPipe/NewPipeExtractor/blob/dev/extractor/src/main/java/org/schabi/newpipe/extractor/services/youtube/extractors/YoutubeStreamExtractor.java) reads attributed text from the secondary watch renderer. [YouTube.js](https://github.com/LuanRT/YouTube.js/blob/main/src/parser/classes/VideoSecondaryInfo.ts) also parses that field. [Invidious](https://github.com/iv-org/invidious/blob/master/src/invidious/videos/parser.cr) processes the player description and the rendered description separately. | Read the main watch column and structured description panel from the HTML already fetched for the requested locale. Preserve paragraph breaks. Keep player text as a fallback without labelling its language. |
| Published translations | The official [videos.list reference](https://developers.google.com/youtube/v3/docs/videos/list) supports the localizations part. A request using hl may return the default text when a translation is missing. | Use the existing Data API integration when configured. Group identical observed texts independently of the provider. |
| Language-specific artwork | [KPanel](https://github.com/kejilion/KPanel/blob/f105719e479ccf0c04e6a690cc7bb3ee737f1180/internal/panel/tutorial_metadata.go) extracts localized image URLs including their query string. | Retain exact observed URLs, locale and video identity. Select the highest available rendition per artwork family. |
| Numbered variants | [Aleph](https://github.com/ianebeckett/aleph/blob/7b4ae34076e01902f698b22dceb4b608bdaad7b0/docs/design.md) records numbered markers as observations. [youtubeVariants.js](https://github.com/dantedelao89/reels-ig-competencia/blob/b2360bc82779c636ee8997069cf8f5a7870afc00/src/youtubeVariants.js) tracks changes on channel cards. The [yt-dlp issue](https://github.com/yt-dlp/yt-dlp/issues/11174) contains example signed URLs. | Preserve distinct observed numbered variants. Channel-card monitoring is a separate capability. The reviewed public readers provide no authoritative live experiment inventory or winner. |

On 6C-xmYnZ_Rc, the Russian watch response supplied a Russian title in the primary renderer and matching Russian descriptions in both the secondary renderer and the expandable description panel. A previous local scan stored the English player description under the Russian request context.

On 2026-12-01, five interleaved quick scans per build of 6C-xmYnZ_Rc used explicit ru/en and refresh on the same host. Before channel discovery, durations were 4.068, 2.610, 5.046, 3.671 and 3.700 seconds. With channel discovery, durations were 5.112, 4.490, 5.353, 4.156 and 4.284 seconds. The median increased from 3.700 to 4.490 seconds. One baseline scan had partial global search results. The Russian uploads tab exposed custom_1 twice and custom_2 three times on different visits, each with a 720-pixel signed rendition. The Russian card title matched the Russian watch title. The primary CDN cover was still requested before any channel work.

The two signed channel renditions decoded to 720 x 404 pixels, with different pixel SHA-256 prefixes (custom_1 c7387d10e8f58171, custom_2 2caef58073be8201). In a separate final-build check of the older 0e3GPea1Tyg, the uploads page did not contain the video. The channel search returned its exact-ID card in 703 ms.

## Finding a pair within one scan, December 1, 2026

Three interleaved runs per build and video, quick mode, ru/en, refresh enabled. The new instance started with an empty database. Subsequent refreshes could re-download recent observed signed URLs. Timings are end-to-end server durations in seconds, in run order.

| Video ID | Previous build | Pair discovery | Numbered artwork in new reports |
| --- | --- | --- | --- |
| 6C-xmYnZ_Rc | 4.928, 3.575, 3.180 | 9.689, 6.277, 4.417 | custom_1 and custom_2, both 720 pixels wide with distinct decoded hashes, in all three scans. Previous build returned the pair once. |
| _c2e1NcI3Sc | 3.214, 2.850, 3.039 | 16.063, 5.818, 7.105 | Russian localized card and custom_3 on the English channel page. No second numbered image observed. |
| q6fgVVmdpgY | 2.435, 2.439, 2.584 | 2.851, 2.572, 2.863 | No numbered artwork observed. Both versions recorded six probes per run. |

Some global search pages lacked an exact match and produced partial reports. Ordinary CDN covers and localized covers were excluded from the numbered pair count. This measures observations from a single host, with live upstream latency and assignment variability.

The 62.607 s automatic Lamborghini scan on December 1 had no numbered card: six locales entered the page queue, the standard image took 5.980 s, the Russian watch took 10.573 s, and eleven other page requests failed near the 15 s timeout. Historical signed URLs were gated on seeing another numbered card. With early revalidation and the revised automatic queue, three forced refreshes against a copy of the same history produced distinct freshly decoded custom_1 and custom_2 after 3.69, 1.93 and 1.42 s; terminal reports took 10.68, 7.91 and 6.39 s. A separate empty-database run observed both on channel cards after 3.27 s and finished in 4.69 s.

## Creator tags on the Lamborghini video, 2026-12-01

For video ID `6C-xmYnZ_Rc`, YouTube's public watch response supplied neither `videoDetails.keywords` nor `og:video:tag`. The HTML keywords element contained only generic YouTube terms. yt-dlp 2026.11.23 returned an empty tag list. [Retatube](https://theretatube.com/youtube-tag-extractor/) and [DigitaVision](https://digitavision.com/free-tools/youtube-tag-extractor/) identified the correct MrBeast video and also returned no tags. Both services report that they use the [YouTube Data API](https://developers.google.com/youtube/data/reference/rest/v3/videos).

The control video `dQw4w9WgXcQ` returned 27 tags in the watch response, yt-dlp, and Retatube. DigitaVision displayed 25. These observations describe what the public sources returned at verification time.

## Parallel downloads and exact preview size, 2026-12-02

Forced refreshes of `wS64_n65u3k` on the same host used the same saved cover observations. The serial build took 5.003, 5.179, and 4.839 seconds in alternating checks. With parallel downloads and the exact 1280 × 720 requirement, three runs took 6.090, 3.399, and 3.882 seconds. Each returned ten distinct 1280 × 720 images. Watch-page requests failed in both sets of runs, while stored image URLs could be revalidated.

One forced refresh of `6C-xmYnZ_Rc` per build went from seven image requests and 5.047 seconds to five image requests and 3.262 seconds. The five 1280 × 720 covers remained, and the two 720 × 404 variants were excluded before download.

A cold quick scan of `wS64_n65u3k` across all 84 locales used a separate empty database per build. The build before parallel downloads took 63.186 seconds and returned ten different 1280 × 720 covers. The first strict-size build took 61.741 seconds and returned only the standard cover. Both made 180 requests, including 170 page requests and ten image requests. The strict build did not try the signed localized maxres addresses. All nine corresponding unsigned addresses returned 404.

The scanner now checks the decoded dimensions of signed localized maxres images even when declared dimensions disagree. An offline cold replay over the 84 locales reproduced all ten decoded image hashes using the successful run's signed URLs and image files. A live repeat was unavailable after YouTube redirected the control watch request to Google's automated-traffic page.
