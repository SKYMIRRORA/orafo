package media

import "orafo/internal/domain"

type ReferenceVideoToolV1 struct {
	SHA256        string `json:"sha256"`
	VersionSHA256 string `json:"versionSha256"`
	Version       string `json:"version"`
}
type ReferenceVideoProfileV1 struct {
	PNGEncoder  string               `json:"pngEncoder"`
	Platform    string               `json:"platform"`
	FFmpeg      ReferenceVideoToolV1 `json:"ffmpeg"`
	FFprobe     ReferenceVideoToolV1 `json:"ffprobe"`
	Limiter     ReferenceVideoToolV1 `json:"limiter"`
	Algorithm   string               `json:"algorithm"`
	PixelFormat string               `json:"pixelFormat"`
	Digest      string               `json:"digest"`
}
type ReferenceVideoFrameV1 struct {
	Index               int    `json:"index"`
	PTS                 int64  `json:"pts"`
	DisplayDurationTick int64  `json:"displayDurationTick"`
	PacketDurationTick  int64  `json:"packetDurationTick"`
	RGBSHA256           string `json:"rgbSha256"`
	CutScorePPM         int    `json:"cutScorePPM"`
}
type ReferenceVideoFactsV1 struct {
	Width            int                     `json:"width"`
	Height           int                     `json:"height"`
	TimeBase         domain.RenderRational   `json:"timeBase"`
	OriginPTS        int64                   `json:"originPTS"`
	EndPTS           int64                   `json:"endPTS"`
	VideoStreamIndex int                     `json:"videoStreamIndex"`
	AudioStreams     int                     `json:"audioStreams"`
	Frames           []ReferenceVideoFrameV1 `json:"frames"`
}
type ReferenceVideoEvidenceV1 struct {
	RequestedBoundaryPTS int64  `json:"requestedBoundaryPTS"`
	FrameIndex           int    `json:"frameIndex"`
	ActualFramePTS       int64  `json:"actualFramePTS"`
	RGBSHA256            string `json:"rgbSha256"`
	PNGSHA256            string `json:"pngSha256"`
	PNGBytes             int64  `json:"pngBytes"`
	PNG                  []byte `json:"-"`
}
type ReferenceVideoSegmentV1 struct {
	StartPTS              int64                    `json:"startPTS"`
	EndPTS                int64                    `json:"endPTS"`
	Origin                string                   `json:"origin"`
	HumanContentConfirmed bool                     `json:"humanContentConfirmed"`
	Evidence              ReferenceVideoEvidenceV1 `json:"evidence"`
}
type ReferenceVideoAnalysisV1 struct {
	SchemaVersion       int                                    `json:"schemaVersion"`
	Kind                string                                 `json:"kind"`
	Request             domain.ReferenceVideoAnalysisRequestV1 `json:"request"`
	Profile             ReferenceVideoProfileV1                `json:"profile"`
	Facts               ReferenceVideoFactsV1                  `json:"facts"`
	FrameManifestDigest string                                 `json:"frameManifestDigest"`
	Segments            []ReferenceVideoSegmentV1              `json:"segments"`
	Digest              string                                 `json:"digest"`
}
type ReferenceVideoSelectionV1 struct {
	SchemaVersion        int                               `json:"schemaVersion"`
	Kind                 string                            `json:"kind"`
	ParentAnalysisDigest string                            `json:"parentAnalysisDigest"`
	Request              domain.ReferenceVideoBoundariesV1 `json:"request"`
	FrameManifestDigest  string                            `json:"frameManifestDigest"`
	Segments             []ReferenceVideoSegmentV1         `json:"segments"`
	Digest               string                            `json:"digest"`
}
