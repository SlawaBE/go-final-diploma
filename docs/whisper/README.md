# Установка Whisper.cpp

## Требования

- Docker
- NVIDIA Tesla P40 (поскольку была под рукой)

## Сборка

Поскольку Tesla P40 имеет устаревшую архитектуру то требуется ручная компилция из исходников (смотри [Dockerfile](./Dockerfile))

```bash
docker build -f docs/whisper/Dockerfile -t whisper-p40:cuda12 .
```

## Скачивание модели для распознавания

```bash
mkdir models
curl -L -o models/ggml-large-v3.bin 'https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-large-v3.bin'
```

## Запуск

```bash
docker run -it --rm --gpus all -p 8080:8080 -v ./models:/models whisper-p40:cuda12 \
    ./whisper-server --host 0.0.0.0 --port 8080 -m /models/ggml-large-v3.bin -l ru
```
