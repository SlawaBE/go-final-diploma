FROM nvidia/cuda:12.6.0-devel-ubuntu22.04 AS builder

# Устанавливаем зависимости для сборки
RUN apt-get update && apt-get install -y \
    build-essential cmake git libgomp1 ffmpeg \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

# Клонируем репозиторий whisper.cpp
RUN git clone https://github.com/ggml-org/whisper.cpp.git .

# Собираем с архитектурой 61 (Pascal) и включаем CUDA
RUN cmake -B build \
    -DGGML_CUDA=ON \
    -DCMAKE_CUDA_ARCHITECTURES="61" \
    -DCMAKE_BUILD_TYPE=Release \
    -DCMAKE_EXE_LINKER_FLAGS="-L/usr/local/cuda/lib64/stubs -lcuda" \
    && cmake --build build --config Release -j4

# Финальный легковесный образ
FROM nvidia/cuda:12.6.0-runtime-ubuntu22.04

# Устанавливаем только runtime-зависимости
RUN apt-get update && apt-get install -y \
    libgomp1 ffmpeg \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

# Копируем собранные бинарники из builder-стадии
COPY --from=builder /app/build/bin/ /app/bin/
COPY --from=builder /app/build/src/ /app/lib/

# Указываем, что контейнер должен использовать GPU
ENV NVIDIA_VISIBLE_DEVICES=all
ENV NVIDIA_DRIVER_CAPABILITIES=compute,utility

WORKDIR /app/bin
