package images

import "fmt"

// exclusion 은 이미지 서버가 다른 카드의 사진을 올려 둔 번호 범위이다 (first 이상 last 이하, 세 자리).
type exclusion struct {
	language, setID string
	first, last     int
}

// exclusions 의 카드는 파일이 있어도 쓰지 않는다 (#20). 카드 이름과 사진(의심되면 인쇄된 번호)을 대조해 어긋남을 확인한 것만 넣는다.
// 근거와 다시 확인하는 방법: mydocs/tech/catalog_collector.md "사진 제외 목록"
var exclusions = []exclusion{
	{"ja", "M1S", 57, 92},  // 057 주소의 사진은 064/063, 078 은 057/063 등 순서가 어긋남
	{"ja", "M4", 103, 103}, // 117/083 의 사진
}

// excludedKeys 는 제외할 카드의 "언어/세트/번호" 목록이다.
var excludedKeys = expand(exclusions)

func expand(list []exclusion) []string {
	var keys []string
	for _, e := range list {
		for n := e.first; n <= e.last; n++ {
			keys = append(keys, imageKey(e.language, e.setID, fmt.Sprintf("%03d", n)))
		}
	}
	return keys
}

func imageKey(language, setID, localID string) string {
	return language + "/" + setID + "/" + localID
}
