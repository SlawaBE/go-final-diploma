# Сервисы-заглушки транскрибации и суммаризации

Для локальной отладки полного конвейера обработки (транскрибация → суммаризация → финализация) без реальных моделей whisper.cpp и Ollama используются HTTP-заглушки. Они воспроизводят API реальных сервисов и возвращают фиксированный текст.

## Сборка

```bash
task build-whisper-stub   # бинарь cmd/whisper-stub/whisper-stub
task build-ollama-stub    # бинарь cmd/ollama-stub/ollama-stub
```

## Whisper-stub

Заглушка whisper.cpp server: принимает multipart-форму с аудио на `POST /inference` и возвращает фиксированную транскрипцию (`response_format=json`). Также доступен `GET /health`.

### Запуск

```bash
./cmd/whisper-stub/whisper-stub -a 'localhost:8081'
```

### Параметры

| Переменная окружения   | Параметр | Значение по умолчанию | Описание                                        |
|------------------------|----------|-----------------------|-------------------------------------------------|
| `WHISPER_STUB_ADDR`    | `-a`     | `localhost:8080`      | Адрес и порт для запуска заглушки               |
| `WHISPER_STUB_DELAY`   | `-d`     | `0`                   | Задержка, имитирующая время инференса (`500ms`) |
| `WHISPER_STUB_TEXT`    | `-t`     | текст по умолчанию    | Фиксированный текст транскрипции в ответах      |
| `WHISPER_STUB_LANGUAGE`| `-l`     | `ru`                  | Язык в ответах заглушки                         |

При отмене запроса во время задержки заглушка отвечает `503 Service Unavailable`.

## Ollama-stub

Заглушка Ollama: принимает `POST /api/chat` с системным промптом и транскрипцией встречи и возвращает фиксированную выжимку в формате `{"message": {"role": "assistant", "content": ...}, "done": true}`. Стриминг (`stream: true`) не поддерживается. Также доступен `GET /health`.

### Запуск

```bash
./cmd/ollama-stub/ollama-stub -a 'localhost:11435'
```

### Параметры

| Переменная окружения | Параметр | Значение по умолчанию    | Описание                                       |
|----------------------|----------|--------------------------|------------------------------------------------|
| `OLLAMA_STUB_ADDR`   | `-a`     | `localhost:11434`        | Адрес и порт для запуска заглушки              |
| `OLLAMA_STUB_DELAY`  | `-d`     | `0`                      | Задержка, имитирующая время инференса (`500ms`)|
| `OLLAMA_STUB_TEXT`   | `-t`     | текст по умолчанию       | Фиксированный текст выжимки в ответах          |
| `OLLAMA_STUB_MODEL`  | `-m`     | `stub-model`             | Имя модели, эхом возвращаемое в ответах        |

При отмене запроса во время задержки заглушка отвечает `503 Service Unavailable`.

## Полный конвейер на заглушках

```bash
task build

./cmd/whisper-stub/whisper-stub -a 'localhost:8081' &
./cmd/ollama-stub/ollama-stub -a 'localhost:11435' &

WHISPER_URL='http://localhost:8081' \
OLLAMA_URL='http://localhost:11435' \
OLLAMA_MODEL='stub-model' \
./cmd/server/server -d 'postgres://login:password@host:port/db_name' -s '/pass/to/file/storage'
```

Если `WHISPER_URL`/`OLLAMA_URL` не заданы, сервер использует встроенные stub-реализации транскрибатора и суммаризатора (без HTTP-запросов). Для Ollama-пути `OLLAMA_MODEL` обязателен при заданном `OLLAMA_URL`.