package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultBaseURL    = "https://api.elevenlabs.io"
	defaultOutputDir  = "output"
	defaultSFXFormat = "mp3_44100_128"
	httpClientTimeout = 10 * time.Minute
)

var soundEffectOutputFormats = []string{
	"mp3_22050_32", "mp3_24000_48", "mp3_44100_32", "mp3_44100_64", "mp3_44100_96",
	"mp3_44100_128", "mp3_44100_192", "pcm_8000", "pcm_16000", "pcm_22050", "pcm_24000",
	"pcm_32000", "pcm_44100", "pcm_48000", "ulaw_8000", "alaw_8000", "opus_48000_32",
	"opus_48000_64", "opus_48000_96", "opus_48000_128", "opus_48000_192",
}

var musicOutputFormats = append([]string{"auto", "mp3_48000_128", "mp3_48000_192", "mp3_48000_240", "mp3_48000_320"},
	soundEffectOutputFormats...)

var soundEffectModels = []string{"eleven_text_to_sound_v3"}

const defaultSoundEffectModel = "eleven_text_to_sound_v3"

var musicModels =[]string{"music_v1", "music_v2", "music_v2_5"}

const defaultMusicModel = "music_v2_5"

type elevenLabsClient struct {
	apiKey    string
	baseURL   string
	outputDir string
	http      *http.Client
}

func newElevenLabsClient(apiKey, outputDir string) *elevenLabsClient {
	if outputDir == "" {
		outputDir = defaultOutputDir
	}
	return &elevenLabsClient{
		apiKey:    apiKey,
		baseURL:   defaultBaseURL,
		outputDir: outputDir,
		http:      &http.Client{Timeout: httpClientTimeout},
	}
}

// ---- Sound effects -------------------------------------------------------

type soundEffectInput struct {
	Text            string   `json:"text" jsonschema:"The text describing the sound effect to generate, e.g. 'Spacious braam suitable for high-impact movie trailer moments'. English recommended."`
	DurationSeconds *float64 `json:"duration_seconds,omitempty" jsonschema:"Duration of the sound in seconds, between 0.5 and 30. Omit to let the model choose a duration from the prompt."`
	PromptInfluence *float64 `json:"prompt_influence,omitempty" jsonschema:"How closely the output follows the prompt, between 0 and 1. Higher is closer but less variable. Default 0.3."`
	Loop            bool     `json:"loop,omitempty" jsonschema:"Create a sound effect that loops smoothly. Default false."`
	ModelID         string   `json:"model_id,omitempty" jsonschema:"Model ID. Allowed: eleven_text_to_sound_v3. Default eleven_text_to_sound_v3."`
	OutputFormat    string   `json:"output_format,omitempty" jsonschema:"Audio output format as codec_samplerate_bitrate, e.g. mp3_44100_128, pcm_44100, opus_48000_128, ulaw_8000. Default mp3_44100_128."`
	EnableLogging   *bool    `json:"enable_logging,omitempty" jsonschema:"Set to false to use zero retention mode (enterprise only). Default true."`
	OutputDir       string   `json:"output_dir,omitempty" jsonschema:"Directory to save the audio file in. Default: ELEVEN_LABS_OUTPUT_DIR or ./output."`
	FileName        string   `json:"file_name,omitempty" jsonschema:"Base name of the saved file without directories. Default: sound_effect_<timestamp>."`
}

type soundEffectBody struct {
	Text            string   `json:"text"`
	DurationSeconds *float64 `json:"duration_seconds,omitempty"`
	PromptInfluence *float64 `json:"prompt_influence,omitempty"`
	Loop            bool     `json:"loop,omitempty"`
	ModelID         string   `json:"model_id,omitempty"`
}

func (c *elevenLabsClient) generateSoundEffect(ctx context.Context, _ *mcp.CallToolRequest, in soundEffectInput) (*mcp.CallToolResult, audioResult, error) {
	if strings.TrimSpace(in.Text) == "" {
		return nil, audioResult{}, fmt.Errorf("text is required")
	}
	if in.DurationSeconds != nil && (*in.DurationSeconds < 0.5 || *in.DurationSeconds > 30) {
		return nil, audioResult{}, fmt.Errorf("duration_seconds must be between 0.5 and 30")
	}
	if in.PromptInfluence != nil && (*in.PromptInfluence < 0 || *in.PromptInfluence > 1) {
		return nil, audioResult{}, fmt.Errorf("prompt_influence must be between 0 and 1")
	}
	modelID := in.ModelID
	if modelID == "" {
		modelID = defaultSoundEffectModel
	}
	if !contains(soundEffectModels, modelID) {
		return nil, audioResult{}, fmt.Errorf("invalid model_id %q", in.ModelID)
	}
	format := in.OutputFormat
	if format == "" {
		format = defaultSFXFormat
	}
	if !contains(soundEffectOutputFormats, format) {
		return nil, audioResult{}, fmt.Errorf("invalid output_format %q", format)
	}

	query := url.Values{"output_format": {format}}
	if in.EnableLogging != nil {
		query.Set("enable_logging", strconv.FormatBool(*in.EnableLogging))
	}

	body := soundEffectBody{
		Text:            in.Text,
		DurationSeconds: in.DurationSeconds,
		PromptInfluence: in.PromptInfluence,
		Loop:            in.Loop,
		ModelID:         modelID,
	}

	data, header, err := c.post(ctx, "/v1/sound-generation", query, body)
	if err != nil {
		return nil, audioResult{}, err
	}
	res, err := c.saveResult(in.OutputDir, in.FileName, "sound_effect", format, data, header)
	if err != nil {
		return nil, audioResult{}, err
	}
	return textResult(res), res, nil
}

// ---- Music ---------------------------------------------------------------

type musicInput struct {
	Prompt                   string `json:"prompt,omitempty" jsonschema:"A text prompt describing the song, e.g. 'Upbeat synthwave track with driving bass and retro arpeggios'. English recommended. Cannot be used together with composition_plan."`
	CompositionPlan          string `json:"composition_plan,omitempty" jsonschema:"A detailed composition plan as a JSON string. For music_v1 use {positive_global_styles, negative_global_styles, sections:[{section_name, positive_local_styles, negative_local_styles, duration_ms, lines, source_from}]}. For music_v2/music_v2_5 use {chunks:[{text, duration_ms, positive_styles, negative_styles, context_adherence, conditioning_ref, condition_strength}]}. Cannot be used together with prompt."`
	MusicLengthMs            *int   `json:"music_length_ms,omitempty" jsonschema:"Length of the song in milliseconds, between 3000 and 600000. Only used with prompt. Omit to let the model choose."`
	ModelID                  string `json:"model_id,omitempty" jsonschema:"Model ID. Allowed: music_v1, music_v2, music_v2_5. Default music_v2_5."`
	Seed                     *int   `json:"seed,omitempty" jsonschema:"Random seed for more consistent results. Exact reproducibility is not guaranteed. Cannot be used together with prompt."`
	ForceInstrumental        bool   `json:"force_instrumental,omitempty" jsonschema:"If true, guarantees an instrumental song (no vocals). Only used with prompt. Default false."`
	RespectSectionsDurations *bool  `json:"respect_sections_durations,omitempty" jsonschema:"Only for composition_plan with music_v1: whether section durations are strictly enforced. Default true."`
	StoreForInpainting       bool   `json:"store_for_inpainting,omitempty" jsonschema:"Store the generated song for inpainting. Default false."`
	SignWithC2PA             bool   `json:"sign_with_c2pa,omitempty" jsonschema:"Sign the generated song with C2PA. Only applies to mp3 output. Default false."`
	OutputFormat             string `json:"output_format,omitempty" jsonschema:"Audio output format as codec_samplerate_bitrate, e.g. mp3_44100_128, mp3_48000_192, pcm_44100. Use auto to let the API choose. Default auto."`
	OutputDir                string `json:"output_dir,omitempty" jsonschema:"Directory to save the audio file in. Default: ELEVEN_LABS_OUTPUT_DIR or ./output."`
	FileName                 string `json:"file_name,omitempty" jsonschema:"Base name of the saved file without directories. Default: music_<timestamp>."`
}

type musicBody struct {
	Prompt                   string          `json:"prompt,omitempty"`
	CompositionPlan          json.RawMessage `json:"composition_plan,omitempty"`
	MusicLengthMs            *int            `json:"music_length_ms,omitempty"`
	ModelID                  string          `json:"model_id,omitempty"`
	Seed                     *int            `json:"seed,omitempty"`
	ForceInstrumental        bool            `json:"force_instrumental,omitempty"`
	RespectSectionsDurations *bool           `json:"respect_sections_durations,omitempty"`
	StoreForInpainting       bool            `json:"store_for_inpainting,omitempty"`
	SignWithC2PA             bool            `json:"sign_with_c2pa,omitempty"`
}

func (c *elevenLabsClient) generateMusic(ctx context.Context, _ *mcp.CallToolRequest, in musicInput) (*mcp.CallToolResult, audioResult, error) {
	hasPrompt := strings.TrimSpace(in.Prompt) != ""
	hasPlan := strings.TrimSpace(in.CompositionPlan) != ""
	if hasPrompt == hasPlan {
		return nil, audioResult{}, fmt.Errorf("specify exactly one of prompt or composition_plan")
	}
	if hasPlan && !json.Valid([]byte(in.CompositionPlan)) {
		return nil, audioResult{}, fmt.Errorf("composition_plan must be valid JSON")
	}
	if in.MusicLengthMs != nil && (*in.MusicLengthMs < 3000 || *in.MusicLengthMs > 600000) {
		return nil, audioResult{}, fmt.Errorf("music_length_ms must be between 3000 and 600000")
	}
	if in.MusicLengthMs != nil && !hasPrompt {
		return nil, audioResult{}, fmt.Errorf("music_length_ms can only be used with prompt")
	}
	if in.ForceInstrumental && !hasPrompt {
		return nil, audioResult{}, fmt.Errorf("force_instrumental can only be used with prompt")
	}
	if in.RespectSectionsDurations != nil && !hasPlan {
		return nil, audioResult{}, fmt.Errorf("respect_sections_durations can only be used with composition_plan")
	}
	if in.ModelID != "" && !contains(musicModels, in.ModelID) {
		return nil, audioResult{}, fmt.Errorf("invalid model_id %q", in.ModelID)
	}
	if in.OutputFormat != "" && !contains(musicOutputFormats, in.OutputFormat) {
		return nil, audioResult{}, fmt.Errorf("invalid output_format %q", in.OutputFormat)
	}

	modelID := in.ModelID
	if modelID == "" {
		modelID = defaultMusicModel
	}

	body := musicBody{
		Prompt:                   in.Prompt,
		MusicLengthMs:            in.MusicLengthMs,
		ModelID:                  modelID,
		Seed:                     in.Seed,
		ForceInstrumental:        in.ForceInstrumental,
		RespectSectionsDurations: in.RespectSectionsDurations,
		StoreForInpainting:       in.StoreForInpainting,
		SignWithC2PA:             in.SignWithC2PA,
	}
	if hasPlan {
		body.CompositionPlan = json.RawMessage(in.CompositionPlan)
	}

	var query url.Values
	format := in.OutputFormat
	if format != "" {
		query = url.Values{"output_format": {format}}
	} else {
		format = "mp3_44100_128"
	}

	data, header, err := c.post(ctx, "/v1/music", query, body)
	if err != nil {
		return nil, audioResult{}, err
	}
	res, err := c.saveResult(in.OutputDir, in.FileName, "music", format, data, header)
	if err != nil {
		return nil, audioResult{}, err
	}
	return textResult(res), res, nil
}

// ---- Shared helpers ------------------------------------------------------

type audioResult struct {
	FilePath    string `json:"file_path" jsonschema:"Absolute path of the saved audio file"`
	ContentType string `json:"content_type" jsonschema:"MIME type reported by the API"`
	Bytes       int    `json:"bytes" jsonschema:"Size of the audio file in bytes"`
	SongID      string `json:"song_id,omitempty" jsonschema:"ID of the generated song (music only), usable for inpainting"`
}

func (c *elevenLabsClient) post(ctx context.Context, path string, query url.Values, body any) ([]byte, http.Header, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, nil, err
	}
	endpoint := c.baseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("xi-api-key", c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("request to ElevenLabs failed: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("ElevenLabs API error (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return data, resp.Header, nil
}

func (c *elevenLabsClient) saveResult(dir, name, kind, format string, data []byte, header http.Header) (audioResult, error) {
	if dir == "" {
		dir = c.outputDir
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return audioResult{}, fmt.Errorf("creating output directory: %w", err)
	}

	base := strings.TrimSpace(filepath.Base(name))
	if name == "" || base == "." || base == string(filepath.Separator) {
		base = fmt.Sprintf("%s_%d", kind, time.Now().Unix())
	}
	ext := extensionFor(format)
	if !strings.HasSuffix(strings.ToLower(base), ext) {
		base += ext
	}

	path, err := filepath.Abs(filepath.Join(dir, base))
	if err != nil {
		return audioResult{}, err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return audioResult{}, fmt.Errorf("writing audio file: %w", err)
	}

	return audioResult{
		FilePath:    path,
		ContentType: header.Get("Content-Type"),
		Bytes:       len(data),
		SongID:      header.Get("Song-Id"),
	}, nil
}

func extensionFor(format string) string {
	switch {
	case strings.HasPrefix(format, "mp3_"):
		return ".mp3"
	case strings.HasPrefix(format, "pcm_"):
		return ".pcm"
	case strings.HasPrefix(format, "ulaw_"):
		return ".ulaw"
	case strings.HasPrefix(format, "alaw_"):
		return ".alaw"
	case strings.HasPrefix(format, "opus_"):
		return ".opus"
	default:
		return ".mp3"
	}
}

func textResult(res audioResult) *mcp.CallToolResult {
	msg := fmt.Sprintf("Saved audio to %s (%d bytes)", res.FilePath, res.Bytes)
	if res.SongID != "" {
		msg += fmt.Sprintf(", song_id=%s", res.SongID)
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: msg}}}
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
