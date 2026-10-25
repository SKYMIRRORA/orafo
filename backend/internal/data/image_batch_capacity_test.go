package data

import "testing"

func TestImageBatchJournalsStayOutsideDocumentAndBranchCopies(t *testing.T) {
	for _, name := range []string{"runtime_image_batch_admissions", "runtime_image_batch_items"} {
		if plane, ok := tablePlane(name); !ok || plane != planeRuntime {
			t.Fatal(name, plane, ok)
		}
		for _, spec := range snapshotDocumentTables {
			if spec.Name == name {
				t.Fatal("batch journal entered snapshot/ZIP", name)
			}
		}
		for _, table := range branchResourceTables {
			if table == name {
				t.Fatal("batch journal entered branch copy", name)
			}
		}
	}
}
