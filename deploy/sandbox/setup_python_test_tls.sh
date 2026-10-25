#!/bin/sh
# Task-owned integration PKI only, never a production identity.
set -eu
umask 077
mkdir /private
openssl req -x509 -newkey rsa:2048 -nodes -keyout /private/ca.key -out /private/ca.crt -days 2 -subj /CN=orafo-python-integration-ca -addext keyUsage=critical,keyCertSign,cRLSign >/dev/null 2>&1
openssl req -newkey rsa:2048 -nodes -keyout /private/server.key -out /private/server.csr -subj /CN=localhost >/dev/null 2>&1
case "${ORAFO_TLS_TEST_NAME:-orafo-sandbox-python-20261021}" in orafo-sandbox-python-20261021|orafo-sandbox-extended-20261021) ;; *) exit 1 ;; esac
printf '%s\n' "subjectAltName=DNS:localhost,DNS:${ORAFO_TLS_TEST_NAME:-orafo-sandbox-python-20261021},IP:127.0.0.1" 'extendedKeyUsage=serverAuth' 'keyUsage=critical,digitalSignature,keyEncipherment' > /private/server.ext
openssl x509 -req -in /private/server.csr -CA /private/ca.crt -CAkey /private/ca.key -CAcreateserial -out /private/server.crt -days 2 -extfile /private/server.ext >/dev/null 2>&1
openssl req -newkey rsa:2048 -nodes -keyout /private/client.key -out /private/client.csr -subj /CN=orafo-python-integration-client >/dev/null 2>&1
printf '%s\n' 'extendedKeyUsage=clientAuth' 'keyUsage=critical,digitalSignature' > /private/client.ext
openssl x509 -req -in /private/client.csr -CA /private/ca.crt -CAkey /private/ca.key -CAcreateserial -out /private/client.crt -days 2 -extfile /private/client.ext >/dev/null 2>&1
openssl rand -hex 48 | tr -d '\n' > /private/service-token
chmod 600 /private/*
