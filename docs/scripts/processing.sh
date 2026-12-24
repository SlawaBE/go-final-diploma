#!/bin/bash

for f in *.mp4
do
    echo "Processing file '${f}' ... "
    out="${f%.mp4}"
    out_wav="${out}.wav"
    out_txt="${out}.txt"
    
    echo "  extract audio ..."
    ffmpeg -i "$f" -vn -ac 1 -ar 16000 -c:a pcm_s16le -y "$out_wav"

    echo "  transcript via Whisper.cpp ..."
    curl -o "w_${out_txt}" 'http://localhost:8080/inference' -F file=@"${out_wav}" -F temperature="0.0" -F response_format="text"
    
    echo "  transcript via Parakeet.cpp ..."
    curl -o "p_${out_txt}" 'http://localhost:8081/v1/audio/transcriptions' -F file=@"${out_wav}" -F response_format="text"
done
