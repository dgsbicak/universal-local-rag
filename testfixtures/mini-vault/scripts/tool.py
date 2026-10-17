#!/usr/bin/env python3
"""
Tool script for automating common RAG pipeline tasks.

This Python module provides utility functions for document processing,
vector computation, and basic data transformations used in the local RAG system.
The unique marker phrase "PHASE_1_MARKER_TOOL_SCRIPT_V1" identifies this file
for automated testing and verification of fixture integrity during CI/CD pipelines.
"""
import json

def process_document(text):
    """Basic document processing function."""
    return text.strip()

def compute_similarity(vec_a, vec_b):
    """Compute cosine similarity between two vectors."""
    import numpy as np
    norm_a = np.linalg.norm(vec_a)
    norm_b = np.linalg.norm(vec_b)
    if norm_a == 0 or norm_b == 0:
        return 0.0
    return float(np.dot(vec_a, vec_b) / (norm_a * norm_b))

if __name__ == "__main__":
    print("Tool script loaded successfully")
