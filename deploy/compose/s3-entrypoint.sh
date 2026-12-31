#!/bin/sh
set -eu
if [ -z "${PITAYA_STORAGE_ACCESS_KEY:-}" ] || [ -z "${PITAYA_STORAGE_SECRET_KEY:-}" ]; then
  echo "PITAYA_STORAGE_ACCESS_KEY and PITAYA_STORAGE_SECRET_KEY are required" >&2
  exit 1
fi
cat > /tmp/s3.json <<EOF
{
  "identities": [
    {
      "name": "pitaya",
      "credentials": [
        {
          "accessKey": "${PITAYA_STORAGE_ACCESS_KEY}",
          "secretKey": "${PITAYA_STORAGE_SECRET_KEY}"
        }
      ],
      "actions": ["Admin", "Read", "Write", "List", "Tagging"]
    }
  ]
}
EOF
exec weed server -dir=/data -s3 -s3.port=8333 -s3.config=/tmp/s3.json
