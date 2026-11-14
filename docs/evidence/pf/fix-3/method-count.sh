#!/bin/sh
# Inventory proof: no new test methods, so the discovered suite count cannot change.
for f in tests/test_preflight.py tests/test_pf_recorder.py; do
  echo "$f methods before: $(git show aebe02b:$f | grep -c '^    def test_') after: $(grep -c '^    def test_' $f)"
  echo "$f subTest calls before: $(git show aebe02b:$f | grep -c 'self.subTest(') after: $(grep -c 'self.subTest(' $f)"
done
