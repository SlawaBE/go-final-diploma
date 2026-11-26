# Установка Whisper.cpp

## Требования

- Docker
- NVIDIA Tesla P40 (поскольку была под рукой)

## Сборка

Поскольку Tesla P40 имеет устаревшую архитектуру то требуется ручная компилция из исходников (смотри [Dockerfile](./Dockerfile))

```bash
docker build -f docs/parakeet/Dockerfile -t parakeet-p40:cuda12 .
```

## Скачивание модели для распознавания

```bash
mkdir models
curl -L -o models/parakeet-tdt-0.6b-v3-f16.gguf https://huggingface.co/mudler/parakeet-cpp-gguf/resolve/main/tdt-0.6b-v3-f16.gguf
```

## Запуск

```bash
docker run -it --rm --gpus all -p 8081:8081 -v ./models:/models parakeet-p40:cuda12 \
    parakeet-server --host 0.0.0.0 --port 8081 --model /models/parakeet-tdt-0.6b-v3-f16.gguf
```
