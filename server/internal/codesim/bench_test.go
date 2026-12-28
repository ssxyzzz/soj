package codesim

import "testing"

// 全班 60 份互抄是最重的形态（整组全量两两比对 1770 对）。
func BenchmarkScanPoolMassCopy60(b *testing.B) {
	docs := make([]*Doc, 60)
	for i := range docs {
		docs[i] = Parse("cpp", cppA)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ScanPool(docs, 0.5)
	}
}

// 60 份结构互不相同、只共用模板：倒排表最散的形态。
func BenchmarkScanPoolDistinct60(b *testing.B) {
	docs := make([]*Doc, 60)
	for i := range docs {
		docs[i] = Parse("cpp", "#include <bits/stdc++.h>\nusing namespace std;\nint main() {\n"+cspHeader+distinctBody(i))
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ScanPool(docs, 0.5)
	}
}

func BenchmarkParse(b *testing.B) {
	for i := 0; i < b.N; i++ {
		Parse("cpp", cppA)
	}
}
