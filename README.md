# music-maker

ElevenLabs の Sound Effects / Music 生成 API を呼び出す MCP (Model Context Protocol) サーバーです (Go 製, stdio)。

## 必要なもの

- Go 1.27 以上 (`go.mod` 準拠, 公式 SDK `github.com/modelcontextprotocol/go-sdk` を使用)
- ElevenLabs の API キー (`ELEVEN_LABS_API_KEY`)

任意: `ELEVEN_LABS_OUTPUT_DIR` (生成ファイルの保存先, 既定値 `./output`)

## セットアップ

### 1. ビルド

```powershell
go build -o music-maker-mcp.exe .
```

### 2. API キーの設定

`.env.example` をコピーして `.env` を作成し、API キーを書き込みます。

```dotenv
# .env
ELEVEN_LABS_API_KEY=your-elevenlabs-api-key
```

サーバーは起動時に次の順序で `.env` を探します。

1. カレントディレクトリ
2. 実行ファイル (`music-maker-mcp.exe`) と同じディレクトリ

既に環境変数が設定されている場合は、そちらが優先され `.env` で上書きされません。

環境変数で設定したい場合は、PowerShell なら次のように指定します。

```powershell
$env:ELEVEN_LABS_API_KEY = "your-elevenlabs-api-key"
```

### 3. VS Code への登録

リポジトリ同梱の `.vscode/mcp.json` がそのまま使えます。

```json
{
  "servers": {
    "music-maker": {
      "type": "stdio",
      "command": "${workspaceFolder}/music-maker-mcp.exe"
    }
  }
}
```

`.env` を使わず、VS Code の入力プロンプトで API キーを聞く場合は次のようにします。

```json
{
  "inputs": [
    {
      "type": "promptString",
      "id": "elevenlabs-api-key",
      "description": "ElevenLabs API key",
      "password": true
    }
  ],
  "servers": {
    "music-maker": {
      "type": "stdio",
      "command": "${workspaceFolder}/music-maker-mcp.exe",
      "env": {
        "ELEVEN_LABS_API_KEY": "${input:elevenlabs-api-key}"
      }
    }
  }
}
```

別のプロジェクトから使う場合は、`command` にこの exe の絶対パスを指定し、`.env` を exe と同じフォルダに置いてください。

## ツール

### `generate_sound_effect`

テキストから効果音を生成します。プロンプトは英語推奨です。

| 引数 | 型 | 必須 | 説明 |
|---|---|---|---|
| `text` | string | ✔ | 効果音の説明 (英語推奨) |
| `duration_seconds` | number | | 0.5〜30 秒。省略時はモデルが決定 |
| `prompt_influence` | number | | 0〜1, 既定 0.3 |
| `loop` | boolean | | シームレスループ |
| `model_id` | string | | `eleven_text_to_sound_v3` (既定) |
| `output_format` | string | | 例: `mp3_44100_128` (既定), `pcm_44100`, `opus_48000_128`, `ulaw_8000` |
| `enable_logging` | boolean | | `false` でゼロリテンションモード (Enterprise のみ) |
| `output_dir` | string | | 保存先ディレクトリ |
| `file_name` | string | | 保存ファイル名 (拡張子は自動付与) |

### `generate_music`

楽曲を生成します。`prompt` か `composition_plan` のどちらか一方を指定します。プロンプトは英語推奨です。

| 引数 | 型 | 必須 | 説明 |
|---|---|---|---|
| `prompt` | string | ※ | 楽曲の説明 (`composition_plan` と併用不可) |
| `composition_plan` | string (JSON) | ※ | 詳細な構成計画 (`prompt` と併用不可) |
| `music_length_ms` | integer | | 3000〜600000 ms. `prompt` の場合のみ有効 |
| `model_id` | string | | `music_v1`, `music_v2`, `music_v2_5` (既定) |
| `seed` | integer | | 再現性のための乱数シード |
| `force_instrumental` | boolean | | `true` でボーカルなし. `prompt` の場合のみ有効 |
| `respect_sections_durations` | boolean | | `composition_plan` + `music_v1` の場合のみ有効 (既定 true) |
| `store_for_inpainting` | boolean | | インペインティング用に保存 (既定 false) |
| `sign_with_c2pa` | boolean | | C2PA 署名 (mp3 のみ, 既定 false) |
| `output_format` | string | | 例: `auto` (既定), `mp3_44100_128`, `mp3_48000_192` |
| `output_dir` | string | | 保存先ディレクトリ |
| `file_name` | string | | 保存ファイル名 (拡張子は自動付与) |

`composition_plan` の書式:

- `music_v1`: `{"positive_global_styles": [...], "negative_global_styles": [...], "sections": [{"section_name": "...", "positive_local_styles": [...], "negative_local_styles": [...], "duration_ms": 10000, "lines": [...]}]}`
- `music_v2` / `music_v2_5`: `{"chunks": [{"text": "...", "duration_ms": 10000, "positive_styles": [...], "negative_styles": [...]}]}`

いずれのツールも成功時は音声ファイルのパス (および楽曲の場合 `song_id`) を返します。音声データ自体は MCP レスポンスには含めません。

## 参考

- [Create sound effect](https://elevenlabs.io/docs/api-reference/text-to-sound-effects/convert) (`POST /v1/sound-generation`)
- [Compose music](https://elevenlabs.io/docs/api-reference/music/compose) (`POST /v1/music`)
