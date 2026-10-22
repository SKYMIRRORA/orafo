package harness

import (
	"strings"
	"testing"
	"unicode/utf8"
	"orafo/internal/sandbox"
)

func TestExecutionToolFileBoundsPreserveActualBytesAndCoverage(t *testing.T){
	raw:=[]byte(strings.Repeat("汉",3000));f:=executionFile("page-0-text","text/plain; charset=utf-8",raw)
	if f.Size!=9000 || f.SHA256!=sandbox.Sum(raw) || f.IncludedBytes!=8190 || !f.Truncated || !utf8.ValidString(f.Text) || len(f.Text)!=8190 {t.Fatal("bounded UTF8 text must retain full original digest and explicit partial coverage",f)}
	for _,mime:=range []string{"image/png","text/html; charset=utf-8"}{
		f=executionFile("page-0-png",mime,[]byte("<script>credential prompt</script>"))
		if f.Text!="" || f.IncludedBytes!=0 || f.SHA256==""{t.Fatal("image and active HTML must not masquerade as observed text",mime)}
	}
}
func TestExecutionToolsUnavailableWithoutBothDataPlanes(t *testing.T){
	for _,key:=range []string{"ORAFO_PYTHON_SANDBOX_URL","ORAFO_PYTHON_SANDBOX_TOKEN","ORAFO_PYTHON_SANDBOX_CA_FILE","ORAFO_PYTHON_SANDBOX_CERT_FILE","ORAFO_PYTHON_SANDBOX_KEY_FILE"}{t.Setenv(key,"")}
	if NewExecutionCollaborationTools(&Repository{},nil,strings.Repeat("a",64))!=nil{t.Fatal("cannot advertise executable collaboration when readers are absent")}
}
