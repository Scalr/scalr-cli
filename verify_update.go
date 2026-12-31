package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	"github.com/sigstore/sigstore-go/pkg/verify"
)

const cliRepo = "Scalr/scalr-cli"

// Bootstrap GitHub's signing roots from https://tuf-repo.github.com/10.root.json.
//
//go:embed github-tuf-root.json
var githubTUFRoot []byte

func verifyUpdate(tag, filename string, archive []byte) error {
	sum := sha256.Sum256(archive)
	digest := hex.EncodeToString(sum[:])
	data, err := fetchUpdate("https://api.github.com/repos/" + cliRepo + "/attestations/sha256:" + digest + "?predicate_type=release")
	if err != nil {
		return err
	}
	var response struct {
		Attestations []struct {
			Bundle json.RawMessage `json:"bundle"`
		} `json:"attestations"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return err
	}
	if len(response.Attestations) == 0 {
		return fmt.Errorf("no GitHub release attestation for %s", filename)
	}

	trusted, err := root.FetchTrustedRootWithOptions(tuf.DefaultOptions().
		WithRoot(githubTUFRoot).
		WithRepositoryBaseURL("https://tuf-repo.github.com").
		WithDisableLocalCache())
	if err != nil {
		return err
	}
	verifier, err := verify.NewVerifier(trusted, verify.WithSignedTimestamps(1))
	if err != nil {
		return err
	}
	// GitHub's release signer has a fixed SAN and no OIDC issuer extension.
	signer, err := verify.NewShortCertificateIdentity("", ".*", "https://dotcom.releases.github.com", "")
	if err != nil {
		return err
	}
	policy := verify.NewPolicy(verify.WithArtifactDigest("sha256", sum[:]), verify.WithCertificateIdentity(signer))
	for _, a := range response.Attestations {
		var b bundle.Bundle
		if err := json.Unmarshal(a.Bundle, &b); err != nil {
			continue
		}
		result, err := verifier.Verify(&b, policy)
		if err != nil {
			continue
		}
		statement := result.Statement
		fields := statement.GetPredicate().GetFields()
		if statement.GetPredicateType() != "https://in-toto.io/attestation/release/v0.2" ||
			fields["repository"].GetStringValue() != cliRepo ||
			fields["repositoryId"].GetStringValue() != "531994593" ||
			fields["tag"].GetStringValue() != tag {
			continue
		}
		// A release signs multiple files. Match the name and digest on the same subject.
		for _, subject := range statement.GetSubject() {
			if subject.GetName() == filename && subject.GetDigest()["sha256"] == digest {
				return nil
			}
		}
	}
	return fmt.Errorf("no valid GitHub release attestation for %s at %s", filename, tag)
}
