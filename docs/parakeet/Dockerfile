FROM nvidia/cuda:12.6.0-devel-ubuntu22.04 AS build

# Устанавливаем зависимости для сборки
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
        build-essential \
        cmake \
        git \
        ca-certificates \
    && rm -rf /var/lib/apt/lists/*

# Скачиваем репозиторий parakeet.cpp
WORKDIR /src
RUN git clone --recursive https://github.com/mudler/parakeet.cpp.git .

RUN rm -rf third_party/ggml/.git && git -C third_party/ggml init -q

# Собираем
RUN cmake -B build \
        -DCMAKE_BUILD_TYPE=Release \
        -DGGML_NATIVE=OFF \
        -DPARAKEET_BUILD_CLI=ON \
        -DPARAKEET_BUILD_SERVER=ON \
        -DPARAKEET_BUILD_TESTS=OFF \
        -DPARAKEET_GGML_CUDA=ON \
        -DGGML_CUDA_NO_VMM=ON \
        -DCMAKE_CUDA_ARCHITECTURES=61 \
    && cmake --build build -j"$(nproc)"

RUN mkdir -p /install/bin /install/lib \
    && cp build/examples/cli/parakeet-cli /install/bin/ \
    && cp build/examples/server/parakeet-server /install/bin/ \
    && find build -name '*.so*' -exec cp -av {} /install/lib/ \;

FROM nvidia/cuda:12.6.0-runtime-ubuntu22.04 AS runtime-base

# Устанавливаем только runtime-зависимости
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
        libgomp1 \
        ca-certificates \
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /install/lib/ /usr/local/lib/
RUN ldconfig

WORKDIR /work

FROM runtime-base AS runtime-server

# Копируем собранные бинарники из builder-стадии
RUN apt-get update && apt-get install -y --no-install-recommends \
        curl \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /install/bin/parakeet-server /usr/local/bin/
COPY --from=build /install/bin/parakeet-cli /usr/local/bin/

EXPOSE 8080
