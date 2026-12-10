package jsonvalue

// MergePatch applies an RFC 7386 JSON Merge Patch: null removes a key, an
// object patch merges recursively, any other patch replaces the target.
// Example: out := jsonvalue.MergePatch(base, override).
func MergePatch(target, patch Value) Value {
	if patch.Kind != KindObject {
		return patch
	}
	if target.Kind != KindObject {
		target = Object()
	}
	members := append([]Member(nil), target.Members...)
	for _, pm := range patch.Members {
		members = patchMember(members, pm)
	}
	return Object(members...)
}

func patchMember(members []Member, pm Member) []Member {
	idx := indexOfKey(members, pm.Key)
	if pm.Value.Kind == KindNull {
		if idx < 0 {
			return members
		}
		return append(members[:idx], members[idx+1:]...)
	}
	if idx < 0 {
		return append(members, Member{Key: pm.Key, Value: MergePatch(Null(), pm.Value)})
	}
	members[idx].Value = MergePatch(members[idx].Value, pm.Value)
	return members
}

func indexOfKey(members []Member, key string) int {
	for i, m := range members {
		if m.Key == key {
			return i
		}
	}
	return -1
}
