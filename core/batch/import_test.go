package batch

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

func TestReadRecords(t *testing.T) {
	type S = contract.Schema
	spec := S{Type: "array", MinItems: 1, MaxItems: contract.Ptr(2), UniqueBy: "id", Items: &S{Type: "object", Properties: map[string]S{"id": {Type: "string"}, "p": {Type: "number"}, "ok": {Type: "boolean"}, "word": {Type: "string"}}, Required: []string{"id", "word"}}}
	datasets := map[string]string{
		".CSV": "\xef\xbb\xbfid,word,ok,p\r\n007,\"a,b\nc\",true,0.3\r\n17,这,false,\r\n",
		"tsv":  "ok\tp\tword\tid\ntrue\t3e-1\t\"a,b\nc\"\t007\nfalse\t\t这\t17",
		"jsonl": `{"id":"007","ok":true,"word":"a,b\nc","p":0.3}
{"id":"17","word":"这","ok":false,"p":null}`,
	}
	want := []any{contract.Object{"id": "007", "word": "a,b\nc", "ok": true, "p": .3}, contract.Object{"id": "17", "word": "这", "ok": false}}
	for format, v := range datasets {
		got, err := ReadRecords(t.Context(), strings.NewReader(v), format, spec)
		if err != nil || !reflect.DeepEqual(want, got) {
			t.Errorf("%s: %v %v", format, err, got)
		}
	}
	for _, input := range []string{"", "id,word\n2", "id,word\n,3", "id,id,word\na,a,word", "id,word,p\n01,a,NaN", "id,word\n1,a\n1,b", "word,id,ok\na,b,yes", "id,word,x\na,b,", "id,word\na,a\nb,b\nc,c", "id,word\n1,\xff", strings.Repeat(",", 65536)} {
		if _, err := ReadRecords(t.Context(), strings.NewReader(input), "csv", spec); err == nil {
			t.Errorf("invalid input length %d accepted", len(input))
		}
	}
	for _, input := range []string{`{"id":"7","id":"6","word":"d"}`, `{"id":"a","word":"d","x":null}`, `{}{}`, `null`} {
		if _, err := ReadRecords(t.Context(), strings.NewReader(input), "jsonl", spec); err == nil {
			t.Errorf("invalid input %s", input)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ReadRecords(ctx, strings.NewReader(""), "tsv", spec); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
