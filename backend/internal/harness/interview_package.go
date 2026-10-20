package harness

import (
	"embed"
	"orafo/internal/domain"
)

// Embedded actual method files are read and hashed with the declared adapter;
// a method/package change creates a different immutable dependency lock.
//
//go:embed interview_program_skill/*.md interview_program_skill/*.json
var interviewProgramPackage embed.FS

func interviewPackageText(name string) string {
	b, e := interviewProgramPackage.ReadFile("interview_program_skill/" + name)
	if e != nil {
		panic(e)
	}
	return string(b)
}
func interviewPackageSHA256() string {
	files, e := interviewProgramPackage.ReadDir("interview_program_skill")
	if e != nil {
		panic(e)
	}
	parts := []domain.Row{}
	for _, f := range files {
		content := interviewPackageText(f.Name())
		parts = append(parts, domain.Row{"path": f.Name(), "bytes": len([]byte(content)), "sha256": domain.ScriptHash(content)})
	}
	return domain.InterviewMethodHash(domain.Row{"adapter": interviewMethodPackage, "files": parts})
}
