#!/bin/bash
# Download ONNX model for embedding generation
set -e

MODEL_PATH="./models/all-MiniLM-L6-v2.onnx"
if [ ! -f "$MODEL_PATH" ]; then
    echo "Downloading all-MiniLM-L6-v2 model..."
    # Using huggingface-cli or wget/curl
    python3 -m pip install --quiet transformers sentence-transformers torch torchvision torchaudio
    cd /tmp && python3 << 'PYEOF'
import numpy as np
from transformers import AutoTokenizer, AutoModel
from sentence_transformers import SentenceTransformer

model = SentenceTransformer('all-MiniLM-L6-v2')
tokens = model.tokenize(['test'])
print(f"Downloaded successfully. Token count: {len(tokens)}")
PYEOF
fi
