"""Task-owned HTTPS+runsc integration, not a replacement Python executor."""
import hashlib
import http.client
import json
from pathlib import Path
import ssl
import time
import os


def main():
    port = int(os.environ.get('ORAFO_PYTHON_TEST_PORT', '8812'))
    assert port in (8812, 8814), 'unowned test port'
    private = Path('/private')
    token = (private / 'service-token').read_text()
    context = ssl.create_default_context(cafile=str(private / 'ca.crt'))
    context.load_cert_chain(str(private / 'client.crt'), str(private / 'client.key'))

    def call(method, path, payload=None, credential=token):
        connection = http.client.HTTPSConnection('localhost', port, context=context, timeout=20)
        headers = {'Authorization': 'Bearer ' + credential, 'Content-Type': 'application/json'}
        connection.request(method, path, json.dumps(payload) if payload is not None else None, headers)
        response = connection.getresponse()
        result = json.loads(response.read())
        status = response.status
        connection.close()
        return status, result

    no_cert = ssl.create_default_context(cafile=str(private / 'ca.crt'))
    rejected_no_certificate = False
    try:
        c = http.client.HTTPSConnection('localhost', port, context=no_cert, timeout=5)
        c.request('GET', '/v1/capabilities')
        c.getresponse()
    except (ssl.SSLError, ConnectionError, OSError):
        rejected_no_certificate = True
    assert rejected_no_certificate, 'missing client certificate accepted'
    assert call('GET', '/v1/capabilities', credential='synthetic-wrong-token')[0] == 401
    status, capabilities = call('GET', '/v1/capabilities')
    assert status == 200 and capabilities['profile'] == 'python-offline-v1'
    code = "import json\nwith open('/input/manifest.json') as f:m=json.load(f)\nwith open('/output/result.json','w') as f:json.dump({'inputSHA256':m['files'][0]['sha256'],'offline':True},f)\n"
    source = b'task-owned synthetic immutable bytes'
    import base64
    request = {'operationId': 'python-mtls-' + str(time.time_ns()), 'profile': 'python-offline-v1',
               'manifest': {'schemaVersion': 1, 'files': [{'assetId': 'synthetic-mtls', 'mediaType': 'image/png', 'sha256': hashlib.sha256(source).hexdigest(), 'data': base64.b64encode(source).decode()}]},
               'program': {'code': code, 'sha256': hashlib.sha256(code.encode()).hexdigest()},
               'outputs': [{'slot': 'result-json', 'mediaType': 'application/json'}]}
    assert call('POST', '/v1/operations', request)[0] == 200
    deadline = time.monotonic() + 20
    while True:
        status, operation = call('GET', '/v1/operations/' + request['operationId'])
        if operation['state'] in ('succeeded', 'failed', 'unknown', 'cancelled'):
            break
        assert time.monotonic() < deadline, 'original operation did not finish'
        time.sleep(.05)
    assert status == 200 and operation['state'] == 'succeeded' and operation['sealed'] and operation['terminationProven'], operation['state']
    assert operation['profileDigest'] == capabilities['profileDigest']
    output = operation['outputs'][0]
    raw = base64.b64decode(output['data'])
    assert hashlib.sha256(raw).hexdigest() == output['sha256']
    assert json.loads(raw)['inputSHA256'] == request['manifest']['files'][0]['sha256']
    assert call('POST', '/v1/operations', request)[1] == operation, 'replay changed original receipt'
    request['program']['code'] += '\n'
    request['program']['sha256'] = hashlib.sha256(request['program']['code'].encode()).hexdigest()
    assert call('POST', '/v1/operations', request)[0] == 409
    summary = {'status': 'passed', 'realRunsc': True, 'mTLS': True, 'clientCertificateRequired': True, 'wrongTokenRejected': True, 'sealedAndTerminationProven': True, 'sameOperationDeduplicated': True, 'conflictingCodeRejected': True, 'profileDigest': capabilities['profileDigest'], 'operationId': operation['operationId'], 'outputSHA256': output['sha256']}
    Path('/state/mtls-result.json').write_text(json.dumps(summary, indent=2) + '\n')
    print(json.dumps(summary))


if __name__ == '__main__':
    main()
