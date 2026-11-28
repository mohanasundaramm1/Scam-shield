"""Canonical lab addresses and destination references. Production supplies its own HMAC key."""
import hashlib
import hmac
import re

LAB_HMAC_KEY = b'marai-scam-shield-fixtures-v2'
ALPHABET = 'qpzry9x8gf2tvdw0s3jn54khce6mua7l'
NETWORKS = ('bitcoin-testnet', 'ethereum-sepolia')


def polymod(values):
    chk = 1
    for value in values:
        top = chk >> 25
        chk = ((chk & 0x1ffffff) << 5) ^ value
        for i, generator in enumerate((0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3)):
            if (top >> i) & 1:
                chk ^= generator
    return chk


def expand(hrp):
    return [ord(c) >> 5 for c in hrp] + [0] + [ord(c) & 31 for c in hrp]


def synth_address(label, network):
    digest = hashlib.sha256(f'marai-lab|{label}|{network}'.encode()).digest()[:20]
    if network == 'ethereum-sepolia':
        return '0x' + digest.hex()
    if network != 'bitcoin-testnet':
        raise ValueError('unsupported network')
    bits = ''.join(f'{b:08b}' for b in digest)
    data = [0] + [int(bits[i:i+5], 2) for i in range(0, len(bits), 5)]
    check = polymod(expand('tb') + data + [0]*6) ^ 1
    return 'tb1' + ''.join(ALPHABET[x] for x in data + [(check >> (5*(5-i))) & 31 for i in range(6)])


def valid_address(network, address):
    if network == 'ethereum-sepolia':
        # Chain selection, not an Ethereum address prefix, enforces testnet use.
        return bool(re.fullmatch(r'0x[0-9a-f]{40}', address))
    if network != 'bitcoin-testnet' or not re.fullmatch(r'tb1q['+ALPHABET+r']{38}', address):
        return False
    return polymod(expand('tb') + [ALPHABET.index(c) for c in address[3:]]) == 1


def destination_ref(network, address, key=LAB_HMAC_KEY):
    if not valid_address(network, address):
        raise ValueError('invalid test-network address')
    # UTF-8(network + NUL + lowercase address); full SHA256, no truncation.
    return 'dref_' + hmac.new(key, (network+'\0'+address.lower()).encode(), hashlib.sha256).hexdigest()
