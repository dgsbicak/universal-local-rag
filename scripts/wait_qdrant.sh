#!/bin/bash
# Wait for Qdrant to become responsive on port 6333
for i in `seq 1 30`; do
    # Check if service responds (any HTTP response is good enough)
    http_code=$(curl -s -o /dev/null -w "%{http_code}" --connect-timeout 5 localhost:6333 || echo "0")
    if [ "$${http_code}" != "0" ]; then
        echo "Qdrant is responding on port 6333 (status: $${http_code})"
        exit 0
    fi
    sleep 2
done
echo "ERROR: Qdrant failed to become healthy within timeout."
exit 1
