# PA04

## Where we stop it

A student bears the cost of an incorrect deduction. The TA must then explain
or reverse it. The PA03 real-model dev run recorded one wrongful deduction
among 65 compliant pairs and caught 25 of 37 violations. These are baseline
measurements. The PA04 held-out result will come from the lecturer's run.
[PA03 evaluator output](eval/runs/real-model/summary.json)

The dev evaluator compares verdicts and evidence to labelled pairs. Before
publication, the TA reviews every violation, every unsure verdict and a
server-selected sample of passes. For each lab, the server ranks pass verdict
IDs using a hash of the lab and verdict IDs and selects the lowest-ranked
10%, rounded up. Reviewing a verdict does not change its rank. New verdicts
can change the sample while submissions are still being judged.

The API test creates 11 passes, one violation and one unsure verdict. The TA
reviews four items instead of thirteen. That saves nine reviews, and a missed
violation among those nine passes could escape detection. Requiring a TA at
every verdict would give up those savings. Publish is the point where the TA
finalizes the lab. The API checks that judging has finished and that every
queued verdict has been reviewed before it changes the publication state.
The test calls Publish directly as a student (403), a TA from another class
(404), and the class TA before and after completing review (409 then 200).
[API test](backend/internal/api/human_gate_test.go)
