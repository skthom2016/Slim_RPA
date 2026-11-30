# SIS sample files, mapped to the flows

Created: 2026-11-30 | Last updated: 2026-11-30

Which sample files exist for each SIS flow, where they are, what shape they have, and what is missing. The samples are in `H:\Neelitech\Slim_RPA_RESOURCES`, outside the repository. They hold customer data, so none of them is committed, and this note lists names, columns and counts only, never values.

Flow numbers follow [README.md](README.md). Layouts of the advice documents and workbooks are in [payment-advice-samples.md](payment-advice-samples.md) and [output-workbook-reference.md](output-workbook-reference.md); folder trees are in [folders-and-files.md](folders-and-files.md).

## 1. The resources folder at a glance

| Folder or file | What it is | Used by |
|---|---|---|
| `DTSS\` | Five days (23, 24, 25, 28 and 30 Sep) of the India entity: 112 PDF advices, 15 saved mail bodies (`.eml`), 122 workbooks | Flows 2, 3, 4 |
| `Payment Advices Int'l\` | Seven day folders (6 distinct days) of the International entity: about 1,150 PDF, 7 images, 1,117 workbooks | Flows 2, 4, 5 |
| `Customer Alias Sheet\` | 16 workbooks, one per entity, each a customer alias list | Flows 4, 5 |
| `BankMaster.xlsx`, `BankMasterInternational.xlsx` | The entity and bank account lists read by the bank check | Flow 1 |
| `MasterConfig.xlsx`, `MasterConfig_International.xlsx` | The settings workbooks (the `Settings` sheet is read) | Flows 1 to 5 |
| `Bot_run_Configurations.xlsx`, `MSS_SXP_BotRun.xlsx`, `Validation Station.xlsx` | Run configuration and validation workbooks of the International run | Flow 5 |
| `PasswordsPDF.txt` | The list of PDF open passwords. It is a secret: it belongs in the credential store, not in a repository | Flow 4 |
| `SIS\` | The UiPath packages (`BankAvailCheck`, `EmailPADispatcher`, `India.Excel.Extraction`, `Payment.Advice.Extraction`), the five process documents, `ProcessOverview.md`, `ExtractionProcess.md`, and the web application `ca_with_pa` | All |
| `SIS\collection_accounting (1).sql` | The database dump of the collection accounting service: 24 tables | Flow 5 and the hand-off |
| `IndianBankCheck\`, `InternationalBankCheck\`, `International_Bot1_SXP.1.0.3\` | The Python collection accounting code with its test data, and the UiPath packages | Flows 1 and 5 |
| `ca_international_SXP\`, `ca_international_SXP_1\` | The International collection accounting service with its bank statement and reconciliation sample files | Flow 5 |

## 2. Flow by flow

### Flow 1: bank statement availability check

| What the flow reads | Sample | Status |
|---|---|---|
| Entity list and bank account names per entity | `BankMaster.xlsx` (India), `BankMasterInternational.xlsx` | Present |
| Settings (receivers, roots) | `MasterConfig.xlsx`, `MasterConfig_International.xlsx` | Present |
| Today's statement folder `...\BankStatements\<dd MMM yyyy>\<entity>\` | No dated statement folder | **Missing** |
| `<entity>_check\bank_statements_check.xlsx` (columns include `BANK_ACCOUNT_NAME` and `AVAILABLE`) | Not found | **Missing** |
| Raw MT940 statement files | None found. The only statement data is the loaded lines in section 3 | **Missing** |

The bank check can be built from the two `BankMaster` workbooks, but a test run needs a made-up dated folder and a check workbook.

### Flow 2: reading the entity mailboxes

| What the flow produces or sees | Sample | Status |
|---|---|---|
| Filed attachments named `<customer or Others>_<date time>_<n>.<ext>` | The 112 PDFs under `DTSS\<date>\DTSS\PDF_JPEG\` and the International PDFs, images included | Present |
| Mails with no attachment, saved as `.eml` | 15 files in `DTSS\<date>\DTSS\MailBody\`. Most are delivery-failure notices | Present, few |
| A mailbox with real mails to read | None. The samples are the filed result, not the inbox | **Missing** |
| Mails that carry a spreadsheet advice | The `XLS` folders are empty in the samples | **Missing** |

The download demo `tracto/demo/mail-attachment/` stands in for the mailbox: a mock mail site with PDF attachments, which exercises the same download step.

### Flow 3: India spreadsheet advices

| What the flow reads or writes | Sample | Status |
|---|---|---|
| Spreadsheet advices received (`PA_<entity>...xlsx`, `XLS\`) | None for India. The International sample holds one four-column spreadsheet (`SlNo`, `Invoice Number`, `Amount`, `TotalCreditedAmount`) | **Missing** for India |
| The standard template `SampleExtract.xlsx` | Not found | **Missing** |
| The consolidated output `Extracted Payment Advices.xlsx` | Present for the Indian entities in `IndianBankCheck\...\test_data\oct 11\` (six workbooks for three entities) | Present |

### Flow 4: PDF advices

| What the flow reads or writes | Sample | Status |
|---|---|---|
| Source PDFs and images | DTSS: 112 PDF in one dominant bank layout plus others. International: about 1,150 PDF and 7 images, 600 or more distinct customer layouts, including 20 encrypted and 5 scanned | Present |
| Per-document result workbooks | `...\Output\PDF_JPEG\Extracted Files\` in every day folder | Present |
| Consolidated `Extracted payment advice.xlsx` | One per day, in both samples. `ca_international_SXP\test_data\` holds more: `MSS Extracted Payment advices.xlsx` (104 rows) and older runs | Present |
| Customer aliases | `Customer Alias Sheet\` (16 workbooks) | Present |
| PDF passwords | `PasswordsPDF.txt` | Present, a secret |
| A handful of named customer remittance PDFs used as test documents | `ca_international_SXP\test_data\` (five PDFs) | Present |

Columns of the International consolidated workbook (15): `ValueDate`, `BeneficiaryName`, `BeneficiaryBankAccountNumber`, `BeneficiaryBankName`, `BeneficiaryBankBSBCode`, `CustomerName`, `CustomerBank`, `UTR / TransactionReferenceNumber`, `InvoiceNumber`, `InvoiceDate`, `InvoiceAmount`, `Other Deduction`, `NetAmount`, `TotalCreditedAmount` and `File name`. The full column list per layout is in [output-workbook-reference.md](output-workbook-reference.md).

### Flow 5: the collection accounting run and the reconciliation

This is where the bank statement lines, the advices and the open invoices meet. All three inputs and the old process's outputs exist for the International entity.

| Role | Sample | Shape |
|---|---|---|
| **Bank statement lines** | `ca_international_SXP\test_data\bankstatement MSS.csv` (197 rows) and `mss bank_statements (1).xlsx` | `STATEMENT_NUMBER`, `LINE_NUMBER`, `TXN_DATE`, `VALUE_DATE`, `TRANSACTION_CODE_DESC`, `TRANSACTION_TYPE`, `ACCOUNT_SERVICER_REF`, `CUSTOMER_REFERENCE`, `CLEARING_SYSTEM_REF`, `STRUCTURED_PAYMENT_REFERENCE`, `ADDITIONAL_ENTRY_INFO`, `RECONCILIATION_REFERENCE`, `DEPOSIT`, `PAYMENT`, `LEGAL_ENTITY` (the CSV adds a leading `id`) |
| **Payment advices** | `MSS Extracted Payment advices.xlsx`, the day workbooks of flow 4 | 15 columns as above, with `UTR / TransactionReferenceNumber` and `TotalCreditedAmount` |
| **Open invoices** | `ca_international_SXP\test_data\outstanding_report.xlsx` (about 2,900 rows) | `ORGANIZATION_ID`, `PARTY_NAME`, `GL_DATE`, `BAL_FUNC_AMT`, `PARTY_ID`, `CUSTOMER_SITE`, `INVOICE_NUMBER`, `RECEIVABLE_ACCT`, `INVOICE_DATE`, `DUE_DATE`, `INVOICE_AMOUNT`, `CUSTOMER_NUMBER`, `UNIT_CODE`, `REC_ACCOUNT` |
| **Statement lines after matching** | `ca_international_SXP\Bank_Statement\BankStatement_Report.xlsx` (about 85 rows) | `VALUE_DATE`, `ADDITIONAL_ENTRY_INFO`, `DEPOSIT`, `LEGAL_ENTITY`, `BANK_ACCOUNT_NAME`, `BANK_ACCOUNT_NUM`, `IS_MATCHED`, `RECEIPT_CREATED`, `MATCHED_INVOICE`, `UTR_NUMBER`, `CUSTOMER_NAME`, `CUSTOMER_ALIAS`, `CUSTOMER_ACCOUNT_NUMBER` |
| **The reconciliation report** | `ca_international_SXP\Final_Report\FinalReconcilReport.xlsx` | Sheets `KPI_Dashboard` (bank transactions, receipts created, payment advices allocated, invoices applied, each with a percentage), `Customer_Recon`, `Transaction_Details` (`IS_3_WAY_MATCHED`, `PAYMENT_ADVICE_STATUS`, `IS_INVOICE_POSTED`), `Receipt_Applied`, `Receipt_Not_Created`, `PA_Not_Allocated`, `Invoice_Not_Applied` |
| **Posting files** | `PostAppliedReceiptsCSVFile.csv`, `MapReceiptToInvoicePostingFile1.csv`, `PostAdjustmentCSVFile.csv`, `PostingFileForIntegratedWorkflow.csv` | Receipt number, transaction id, customer name, amount applied, comments, instalment, bot id |
| **UTR naming rule** | `ca_international_SXP\test_data\UTR number format.txt` | Entity name, receipt date and an integer, in the form `<entity> Receipt <dd-MM-yyyy> <n>` |
| **BPAY report** | `ca_international_SXP\Bpay_Report.xlsx` | `Amount`, `BPayDate`, `ReceiptNumber`, `InvoiceNumber`, `AccountNumber`, `ReceiptID`; empty in the sample |
| **The database** | `SIS\collection_accounting (1).sql` | 24 tables, among them `bankstatement`, `bankstatement_unprocessed`, `payment_advice`, `payment_advice_invoice`, `pa_to_bank`, `pa_to_pai`, `receipt_created`, `receipt_applied`, `outstanding`, `customer_alias`, `unidentified_recipt`, `bot_run` and `settings` |
| **Run configuration** | `Bot_run_Configurations.xlsx`, `MSS_SXP_BotRun.xlsx`, `Response_Report` cells `B2` and `B3` | Per [SIS-05](SIS-05-international-bot1.md) |

The three-way match in the old report is: a statement deposit, a payment advice (matched through the UTR and amount) and the open invoices it pays. A test of the reconciliation can use the first three rows above as inputs and the reconciliation report and posting files as the expected result.

For the Indian entities the same roles are filled only in part: the extracted advice workbooks (`IndianBankCheck\...\test_data\oct 11\`), `bank.xlsx`, `Unidentified.xlsx` and the posting CSVs exist, but there are no Indian bank statement lines and no Indian outstanding report.

## 3. What is missing, in priority order

1. **Raw MT940 files.** Flow 1 checks for them and the collection accounting service loads them, but only the loaded lines (CSV and `.xlsx`, International entity) are in the samples. A real MT940 file is needed to confirm the folder layout and the file format.
2. **A dated statement folder and `bank_statements_check.xlsx`**, for testing flow 1 end to end.
3. **Indian bank statement lines and an Indian outstanding report**, for reconciling the Indian entities.
4. **A real mailbox export**, or a longer run of `.eml` files with attachments, for flow 2. Today's 15 mail bodies are mostly delivery-failure notices.
5. **An Indian spreadsheet advice** (`PA_<entity>...xlsx`) and `SampleExtract.xlsx`, for flow 3.

## 4. Using the samples

- **Keep them outside the repository.** They contain customer names, bank accounts, invoice numbers and amounts. For a committed test fixture, make a reduced copy with the values replaced.
- **Treat `PasswordsPDF.txt` as a secret.** In NeeliRPA the PDF passwords belong in the Orchestrator secrets, as variables of a group the extraction process may read.
- **The International set is the better basis for the reconciliation**, because it has the statement lines, the advices, the open invoices and the finished report for the same entity.
