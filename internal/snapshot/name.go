// Copyright (C) 2026 Pierre Poissinger
// SPDX-License-Identifier: GPL-3.0-or-later

package snapshot

import (
	"fmt"

	"github.com/pijalu/got/internal/artifact"
)

// ValidateRepositoryName prevents signed display metadata from becoming a
// traversal path or an unbounded filesystem name.
func ValidateRepositoryName(name string) error {
	if err := artifact.ValidateName(name); err != nil {
		return fmt.Errorf("%w: unsafe repository name: %v", ErrInvalidSnapshot, err)
	}
	return nil
}
