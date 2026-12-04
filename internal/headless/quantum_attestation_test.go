package headless

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"github.com/james-gibson/isotope"
)

// mldsaCertificateFixture mints an ML-DSA-65 root and the certificate it issues
// for an ML-DSA-65 cluster key, returning the two environment values lezz would
// hand this instance.
func mldsaCertificateFixture(t *testing.T, cluster string) (certEnv, keyEnv string, rootPub *mldsa.PublicKey) {
	t.Helper()
	rootKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatalf("generate root: %v", err)
	}
	clusterKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatalf("generate cluster key: %v", err)
	}
	cert, err := isotope.SignCertificateMLDSA65(isotope.Certificate{
		Cluster:   cluster,
		PublicKey: base64.StdEncoding.EncodeToString(clusterKey.PublicKey().Bytes()),
		Issuer:    isotope.PublicSeedCluster,
		Scope:     []string{isotope.ScopeAttest},
	}, rootKey)
	if err != nil {
		t.Fatalf("sign certificate: %v", err)
	}
	body, err := json.Marshal(cert)
	if err != nil {
		t.Fatalf("marshal certificate: %v", err)
	}
	return base64.StdEncoding.EncodeToString(body),
		base64.StdEncoding.EncodeToString(clusterKey.Bytes()),
		rootKey.PublicKey()
}

// TestClusterAttestationFromAnMLDSACertificate is the post-quantum handover: the
// certificate names an ML-DSA-65 cluster key, and the receipt it produces is
// verifiable by anyone who pins the ML-DSA root.
func TestClusterAttestationFromAnMLDSACertificate(t *testing.T) {
	certEnv, keyEnv, rootPub := mldsaCertificateFixture(t, "demo-1234")
	t.Setenv(EnvClusterCert, certEnv)
	t.Setenv(EnvClusterKey, keyEnv)

	att := clusterAttestation("127.0.0.1:9090")
	if att == nil {
		t.Fatal("no attestation from an ML-DSA certificate and key")
	}
	if att.EffectiveScheme() != isotope.SchemeMLDSA65 {
		t.Fatalf("scheme = %q, want %q", att.EffectiveScheme(), isotope.SchemeMLDSA65)
	}
	if att.Cert == nil || att.Cert.Cluster != "demo-1234" {
		t.Fatalf("receipt carries the wrong certificate: %+v", att.Cert)
	}
	keyring := isotope.Keyring{MLDSARoots: map[string]*mldsa.PublicKey{isotope.PublicSeedCluster: rootPub}}
	if err := att.VerifyWith(keyring, "127.0.0.1:9090", time.Now(), 0); err != nil {
		t.Fatalf("ML-DSA receipt does not verify against the pinned root: %v", err)
	}
	if err := att.VerifyWith(keyring, "127.0.0.1:9091", time.Now(), 0); err == nil {
		t.Fatal("ML-DSA receipt verified for a different endpoint")
	}
}

// TestMLDSACertificateRejectsAClassicalKey: the certificate is the authority on
// the key's algorithm, so a 32-byte ed25519 seed must not be read as an ML-DSA
// seed even though both are 32 bytes.
func TestMLDSACertificateRejectsAClassicalKey(t *testing.T) {
	certEnv, _, _ := mldsaCertificateFixture(t, "demo-1234")
	_, otherKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	t.Setenv(EnvClusterCert, certEnv)
	t.Setenv(EnvClusterKey, base64.StdEncoding.EncodeToString(otherKey))
	if att := clusterAttestation("127.0.0.1:9090"); att != nil {
		t.Fatalf("attestation = %+v, want nil (classical key does not match the ML-DSA certificate)", att)
	}
}

// TestEd25519RootCertifiesAnMLDSACluster is the migration shape: the issuer is
// still Ed25519, but the cluster key and receipt are post-quantum.
func TestEd25519RootCertifiesAnMLDSACluster(t *testing.T) {
	rootPub, rootPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate root: %v", err)
	}
	clusterKey, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatalf("generate cluster key: %v", err)
	}
	cert, err := isotope.SignCertificate(isotope.Certificate{
		Cluster:   "demo-1234",
		PublicKey: base64.StdEncoding.EncodeToString(clusterKey.PublicKey().Bytes()),
		Issuer:    isotope.PublicSeedCluster,
		Scope:     []string{isotope.ScopeAttest},
	}, rootPriv)
	if err != nil {
		t.Fatalf("sign certificate: %v", err)
	}
	body, err := json.Marshal(cert)
	if err != nil {
		t.Fatalf("marshal certificate: %v", err)
	}
	t.Setenv(EnvClusterCert, base64.StdEncoding.EncodeToString(body))
	t.Setenv(EnvClusterKey, base64.StdEncoding.EncodeToString(clusterKey.Bytes()))

	att := clusterAttestation("127.0.0.1:9090")
	if att == nil || att.EffectiveScheme() != isotope.SchemeMLDSA65 {
		t.Fatalf("attestation = %+v, want an ML-DSA receipt", att)
	}
	keyring := isotope.Keyring{Roots: map[string]ed25519.PublicKey{isotope.PublicSeedCluster: rootPub}}
	if err := att.VerifyWith(keyring, "127.0.0.1:9090", time.Now(), 0); err != nil {
		t.Fatalf("ML-DSA receipt under an Ed25519 root does not verify: %v", err)
	}
}
