package b

import "testing"

func TestParsePortalFiles(t *testing.T) {
	cases := []struct {
		portal, donations, payouts string
		wantTxn                    string
		wantAmount, wantFee        int64
		wantDay                    string
		wantPayout                 string
		wantNet                    int64
	}{
		{"brightgive",
			"Transaction ID,Donor Name,Donor Email,Amount,Fee,Date\r\nA-901,Asha Menon,asha.menon@example.org,50.00,1.50,28/10/2026\r\n",
			"Payout ID,Paid On,Transaction ID,Amount,Fee,Net\r\nPA-77,03/11/2026,A-901,50.00,1.50,48.50\r\n",
			"A-901", 5000, 150, "2026-10-28", "PA-77", 4850},
		{"openheart",
			// 22:10 on 31 Oct in the organisation's zone is 16:40 UTC: the donation's day stays 31 Oct.
			"id;donor;email;gross;fee;currency;donated_at\nB-19;Grace Lee;grace.lee@example.org;1.030,00;0,90;INR;2026-10-31T16:40:00Z\n",
			"payout_id;settled_on;donation_id;net\nPB-7;2026-11-07;B-19;29,10\n",
			"B-19", 103000, 90, "2026-10-31", "PB-7", 2910},
		{"kindly",
			"Ref\tSupporter\tEmail\tGross\tFee\tNet\tReceived\r\nC-3001\tHari Das\thari.das@example.org\t200.00\t6.00\t194.00\t05 Oct 2026 10:00\r\n",
			"Settlement Ref\tSettled\tRef\tNet\r\nKC-12\t09 Oct 2026\tC-3001\t194.00\r\n",
			"C-3001", 20000, 600, "2026-10-05", "KC-12", 19400},
	}
	for _, c := range cases {
		p := PortalByKey(c.portal)
		ds, problems, err := p.ParseDonations([]byte(c.donations))
		if err != nil || len(problems) > 0 || len(ds) != 1 {
			t.Fatalf("%s donations: %v %v %d", c.portal, err, problems, len(ds))
		}
		d := ds[0]
		if d.Txn != c.wantTxn || d.Amount != c.wantAmount || d.Fee != c.wantFee || d.DonatedOn.Format("2006-01-02") != c.wantDay || d.Portal != c.portal {
			t.Errorf("%s donation: %+v", c.portal, d)
		}
		ls, problems, err := p.ParsePayouts([]byte(c.payouts))
		if err != nil || len(problems) > 0 || len(ls) != 1 {
			t.Fatalf("%s payouts: %v %v %d", c.portal, err, problems, len(ls))
		}
		if ls[0].Payout != c.wantPayout || ls[0].Net != c.wantNet || ls[0].Txn != c.wantTxn {
			t.Errorf("%s payout: %+v", c.portal, ls[0])
		}
	}
}

func TestParseRejectsChangedLayoutAndBadRows(t *testing.T) {
	p := PortalByKey("brightgive")
	if _, _, err := p.ParseDonations([]byte("Txn,Donor\r\nA-1,X\r\n")); err == nil {
		t.Error("a file without the portal's columns was accepted")
	}
	ds, problems, err := p.ParseDonations([]byte("Transaction ID,Donor Name,Donor Email,Amount,Fee,Date\r\nA-1,X,x@y,0.00,0,01/10/2026\r\nA-2,Y,y@y,10.00,0.30,02/10/2026\r\n"))
	if err != nil || len(ds) != 1 || len(problems) != 1 {
		t.Errorf("want 1 donation and 1 problem, got %d, %v, %v", len(ds), problems, err)
	}
}

func TestContainsWord(t *testing.T) {
	if !containsWord("BRIGHTGIVE PAYOUT PA-77", "PA-77") || containsWord("BRIGHTGIVE PAYOUT PA-771", "PA-77") {
		t.Error("payout reference matching is wrong")
	}
}
