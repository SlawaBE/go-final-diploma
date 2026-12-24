# Вспомогательные скрипты

## Установка `ffmpeg`

```bash
apt update
apt install ffmpeg
```

## Вырезать звук из видео

```bash
ffmpeg ffmpeg -i video.mp4 -vn -ac 1 -ar 16000 -c:a pcm_s16le -y audio.wav
```

## Получить транскрибацию через Whisper

```bash
curl -o text.json 'http://localhost:8080/inference' -F file=@audio.wav -F temperature="0.0" -F response_format=json
```

## Получить транскрибацию через Parakeet
```bash
curl -o text.json 'http://localhost:8080/v1/audio/transcriptions' -F file=@audio.wav -F response_format=json
```
