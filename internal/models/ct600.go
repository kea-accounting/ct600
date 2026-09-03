package models

type CompanyInfo struct {
	CompanyName   *string `json:"company_name,omitempty"`    // 1
	TypeOfCompany *string `json:"type_of_company,omitempty"` // 4
}

type AboutThisReturn struct {
	RepaymentsThisPeriod                              *bool               `json:"repayments_this_period,omitempty"`                                  // 40
	MakingMoreThanOneReturnNow                        *bool               `json:"making_more_than_one_return_now,omitempty"`                         // 50
	EstimatedFigures                                  *bool               `json:"estimated_figures,omitempty"`                                       // 55
	CompanyPartOfGroupNotSmall                        *bool               `json:"company_part_of_group_not_small,omitempty"`                         // 60
	NoticeOfDisclosableAvoidanceSchemes               *bool               `json:"notice_of_disclosable_avoidance_schemes,omitempty"`                 // 65
	CompensatingAdjustmentClaimed                     *bool               `json:"compensating_adjustment_claimed,omitempty"`                         // 70
	CompanyQualifiesForSMEExemption                   *bool               `json:"company_qualifies_for_sme_exemption,omitempty"`                     // 75
	AttachedAccountsAndComputationsForThisPeriod      *bool               `json:"attached_accounts_and_computations_for_this_period,omitempty"`      // 80
	AttachedAccountsAndComputationsForDifferentPeriod *bool               `json:"attached_accounts_and_computations_for_different_period,omitempty"` // 85
	ReasonForNotAttachingAccounts                     *string             `json:"reason_for_not_attaching_accounts,omitempty"`                       // 90
	SupplementaryPages                                *SupplementaryPages `json:"supplementary_pages,omitempty"`
}

type SupplementaryPages struct {
	CT600A *bool `json:"ct600_a,omitempty"` // 95
	CT600B *bool `json:"ct600_b,omitempty"` // 100
	CT600C *bool `json:"ct600_c,omitempty"` // 105
	CT600D *bool `json:"ct600_d,omitempty"` // 110
	CT600E *bool `json:"ct600_e,omitempty"` // 115
	CT600F *bool `json:"ct600_f,omitempty"` // 120
	CT600G *bool `json:"ct600_g,omitempty"` // 125
	CT600H *bool `json:"ct600_h,omitempty"` // 130
	CT600I *bool `json:"ct600_i,omitempty"` // 135
	CT600J *bool `json:"ct600_j,omitempty"` // 140
	CT600K *bool `json:"ct600_k,omitempty"` // 141
	CT600L *bool `json:"ct600_l,omitempty"` // 142
	CT600M *bool `json:"ct600_m,omitempty"` // 143
	CT600N *bool `json:"ct600_n,omitempty"` // 144
	CT600P *bool `json:"ct600_p,omitempty"` // 96
}

type Income struct {
	BanksAndOtherFinancialConcerns         *bool    `json:"banks_and_other_financial_concerns,omitempty"`           // 150
	NetOfCarryingBackDeficit               *bool    `json:"net_of_carrying_back_deficit,omitempty"`                 // 172
	AnnualPaymentsNotOtherwiseCharged      *float64 `json:"annual_payments_not_otherwise_charged,omitempty"`        // 175
	NonExemptDividendsFromNonUKResident    *float64 `json:"non_exempt_dividends_from_non_uk_resident,omitempty"`    // 180
	IncomeTaxDeducted                      *float64 `json:"income_tax_deducted,omitempty"`                          // 185
	NonTradingGainsOnIntangibleFixedAssets *float64 `json:"non_trading_gains_on_intangible_fixed_assets,omitempty"` // 195
	TonnageTaxProfits                      *float64 `json:"tonnage_tax_profits,omitempty"`                          // 200
	IncomeNotUnderAnyOtherHeading          *float64 `json:"income_not_under_any_other_heading,omitempty"`           // 205
}

type ChargeableGains struct {
	GrossChargeableGains                   *float64 `json:"gross_chargeable_gains,omitempty"`                     // 210
	AllowableLossesIncludingBroughtForward *float64 `json:"allowable_losses_including_brought_forward,omitempty"` // 215
	NetChargeableGains                     *float64 `json:"net_chargeable_gains,omitempty"`                       // 220
}

type DeductionsAndReliefs struct {
	LossesBroughtForwardAgainstInvestmentIncome *float64 `json:"losses_brought_forward_against_investment_income,omitempty"` // 225
	NonTradeDeficitsBroughtForward              *float64 `json:"non_trade_deficits_brought_forward,omitempty"`               // 230
	LossesOnUnquotedShares                      *float64 `json:"losses_on_unquoted_shares,omitempty"`                        // 240
	ManagementExpenses                          *float64 `json:"management_expenses,omitempty"`                              // 245
	CapitalAllowancesForManagement              *float64 `json:"capital_allowances_for_management,omitempty"`                // 255
	NonTradeDeficitsForThisPeriod               *float64 `json:"non_trade_deficits_for_this_period,omitempty"`               // 260
	CarriedForwardNonTradeDeficits              *float64 `json:"carried_forward_non_trade_deficits,omitempty"`               // 263
	NonTradingLossesOnIntangibleFixedAssets     *float64 `json:"non_trading_losses_on_intangible_fixed_assets,omitempty"`    // 265
	TradingLossesOfThisOrLaterPeriod            *float64 `json:"trading_losses_of_this_or_later_period,omitempty"`           // 275
	AmountsCarriedBackFromLaterPeriodsIncluded  *bool    `json:"amounts_carried_back_from_later_periods_included,omitempty"` // 280
	TradingLossesCarriedForward                 *float64 `json:"trading_losses_carried_forward,omitempty"`                   // 285
	NonTradeCapitalAllowances                   *float64 `json:"non_trade_capital_allowances,omitempty"`                     // 290
	QualifyingDonations                         *float64 `json:"qualifying_donations,omitempty"`                             // 305
	GroupRelief                                 *float64 `json:"group_relief,omitempty"`                                     // 310
	GroupReliefForCarriedForwardLosses          *float64 `json:"group_relief_for_carried_forward_losses,omitempty"`          // 312
}

type TaxCalculation struct {
	RingFenceProfitsIncluded         *bool    `json:"ring_fence_profits_included,omitempty"`           // 320
	NorthernIrelandProfitsIncluded   *bool    `json:"northern_ireland_profits_included,omitempty"`     // 325
	FY1                              *int     `json:"fy1,omitempty"`                                   // 330
	FY1Profit1                       *float64 `json:"fy1_profit_1,omitempty"`                          // 335
	FY1RateOfTax1                    *float64 `json:"fy1_rate_of_tax_1,omitempty"`                     // 340
	FY1Tax1                          *float64 `json:"fy1_tax_1,omitempty"`                             // 345
	FY1Profit2                       *float64 `json:"fy1_profit_2,omitempty"`                          // 350
	FY1RateOfTax2                    *float64 `json:"fy1_rate_of_tax_2,omitempty"`                     // 355
	FY1Tax2                          *float64 `json:"fy1_tax_2,omitempty"`                             // 360
	FY1Profit3                       *float64 `json:"fy1_profit_3,omitempty"`                          // 365
	FY1RateOfTax3                    *float64 `json:"fy1_rate_of_tax_3,omitempty"`                     // 370
	FY1Tax3                          *float64 `json:"fy1_tax_3,omitempty"`                             // 375
	FY2                              *int     `json:"fy2,omitempty"`                                   // 380
	FY2Profit1                       *float64 `json:"fy2_profit_1,omitempty"`                          // 385
	FY2RateOfTax1                    *float64 `json:"fy2_rate_of_tax_1,omitempty"`                     // 390
	FY2Tax1                          *float64 `json:"fy2_tax_1,omitempty"`                             // 395
	FY2Profit2                       *float64 `json:"fy2_profit_2,omitempty"`                          // 400
	FY2RateOfTax2                    *float64 `json:"fy2_rate_of_tax_2,omitempty"`                     // 405
	FY2Tax2                          *float64 `json:"fy2_tax_2,omitempty"`                             // 410
	FY2Profit3                       *float64 `json:"fy2_profit_3,omitempty"`                          // 415
	FY2RateOfTax3                    *float64 `json:"fy2_rate_of_tax_3,omitempty"`                     // 420
	FY2Tax3                          *float64 `json:"fy2_tax_3,omitempty"`                             // 425
	MarginalReliefForRingFenceTrades *float64 `json:"marginal_relief_for_ring_fence_trades,omitempty"` // 435
}

type ReliefsAndDeductions struct {
	CommunityInvestmentRelief          *float64 `json:"community_investment_relief,omitempty"`             // 445
	DoubleTaxationRelief               *float64 `json:"double_taxation_relief,omitempty"`                  // 450
	UnderlyingRateReliefClaim          *bool    `json:"underlying_rate_relief_claim,omitempty"`            // 455
	AmountCarriedBackFromLaterPeriod   *bool    `json:"amount_carried_back_from_later_period,omitempty"`   // 460
	AdvanceCorporationTax              *float64 `json:"advance_corporation_tax,omitempty"`                 // 465
	CJRSAndJobSupportSchemeReceived    *float64 `json:"cjrs_and_job_support_scheme_received,omitempty"`    // 471
	CJRSAndJobSupportSchemeEntitlement *float64 `json:"cjrs_and_job_support_scheme_entitlement,omitempty"` // 472
	CJRSOverpaymentAlreadyAssessed     *float64 `json:"cjrs_overpayment_already_assessed,omitempty"`       // 473
	OtherCoronavirusOverpayments       *float64 `json:"other_coronavirus_overpayments,omitempty"`          // 474
}

type TaxReconciliation struct {
	TaxPayableOnLoansToParticipators              *float64 `json:"tax_payable_on_loans_to_participators,omitempty"`              // 480
	CompletedBoxA70                               *bool    `json:"completed_box_a70,omitempty"`                                  // 485
	CFCTaxPayable                                 *float64 `json:"cfc_tax_payable,omitempty"`                                    // 490
	BankLevyPayable                               *float64 `json:"bank_levy_payable,omitempty"`                                  // 495
	BankSurchargePayable                          *float64 `json:"bank_surcharge_payable,omitempty"`                             // 496
	CFCTaxAndBankLevyPayable                      *float64 `json:"cfc_tax_and_bank_levy_payable,omitempty"`                      // 500
	SupplementaryChargePayable                    *float64 `json:"supplementary_charge_payable,omitempty"`                       // 505
	IncomeTaxDeductedFromGrossIncome              *float64 `json:"income_tax_deducted_from_gross_income,omitempty"`              // 515
	IncomeTaxRepayableToCompany                   *float64 `json:"income_tax_repayable_to_company,omitempty"`                    // 520
	SelfAssessmentBeforeRestitutionAndCoronavirus *float64 `json:"self_assessment_before_restitution_and_coronavirus,omitempty"` // 525
	CoronavirusSupportSchemesOverpaymentNowDue    *float64 `json:"coronavirus_support_schemes_overpayment_now_due,omitempty"`    // 526
	RestitutionTax                                *float64 `json:"restitution_tax,omitempty"`                                    // 527
	ResearchAndDevelopmentCredit                  *float64 `json:"research_and_development_credit,omitempty"`                    // 530
	// 535 not currently used
	CreativeTaxCredit                          *float64 `json:"creative_tax_credit,omitempty"`                              // 540
	TotalOfRAndDCreditAndCreativeTaxCredit     *float64 `json:"total_of_r_and_d_credit_and_creative_tax_credit,omitempty"`  // 545
	LandRemediationTaxCredit                   *float64 `json:"land_remediation_tax_credit,omitempty"`                      // 550
	LifeAssuranceCompanyTaxCredit              *float64 `json:"life_assurance_company_tax_credit,omitempty"`                // 555
	TotalLandRemediationAndLifeAssurance       *float64 `json:"total_land_remediation_and_life_assurance,omitempty"`        // 560
	CapitalAllowancesFirstYearTaxCredit        *float64 `json:"capital_allowances_first_year_tax_credit,omitempty"`         // 565
	SurplusRAndDOrCreativeTaxCreditPayable     *float64 `json:"surplus_r_and_d_or_creative_tax_credit_payable,omitempty"`   // 570
	LandRemediationOrLifeAssurancePayable      *float64 `json:"land_remediation_or_life_assurance_payable,omitempty"`       // 575
	CapitalAllowancesFirstYearTaxCreditPayable *float64 `json:"capital_allowances_first_year_tax_credit_payable,omitempty"` // 580
	RingFenceCorporationTaxIncluded            *bool    `json:"ring_fence_corporation_tax_included,omitempty"`              // 585
	NICorporationTaxIncluded                   *bool    `json:"ni_corporation_tax_included,omitempty"`                      // 586
	TaxAlreadyPaid                             *float64 `json:"tax_already_paid,omitempty"`                                 // 595
	GroupTaxRefundsSurrenderedToThisCompany    *float64 `json:"group_tax_refunds_surrendered_to_this_company,omitempty"`    // 610
	RAndDExpenditureCreditsSurrendered         *float64 `json:"r_and_d_expenditure_credits_surrendered,omitempty"`          // 615
}

type Indicators struct { // 616-655
	ExportYesGoods                            *bool    `json:"export_yes_goods,omitempty"`                                // 616
	ExportYesServices                         *bool    `json:"export_yes_services,omitempty"`                             // 617
	ExportNoNeither                           *bool    `json:"export_no_neither,omitempty"`                               // 618
	FrankedInvestmentIncome                   *float64 `json:"franked_investment_income,omitempty"`                       // 620
	NumberOf51PercentGroupCompanies           *int     `json:"number_of_51_percent_group_companies,omitempty"`            // 625
	ShouldHaveMadeInstalmentPaymentsLarge     *bool    `json:"should_have_made_instalment_payments_large,omitempty"`      // 630
	ShouldHaveMadeInstalmentPaymentsVeryLarge *bool    `json:"should_have_made_instalment_payments_very_large,omitempty"` // 631
	WithinAGroupPaymentsArrangement           *bool    `json:"within_a_group_payments_arrangement,omitempty"`             // 635
	WrittenDownOrSoldIntangibleAssets         *bool    `json:"written_down_or_sold_intangible_assets,omitempty"`          // 640
	MadeCrossBorderRoyaltyPayments            *bool    `json:"made_cross_border_royalty_payments,omitempty"`              // 645
	EatOutToHelpOutScheme                     *float64 `json:"eat_out_to_help_out_scheme,omitempty"`                      // 647
	ClaimMadeBySME                            *bool    `json:"claim_made_by_sme,omitempty"`                               // 650
	ClaimMadeByLargeCompany                   *bool    `json:"claim_made_by_large_company,omitempty"`                     // 655
}

type InformationAboutEnhancedExpenditure struct {
	RAndDEnhancedExpenditure                       *float64 `json:"r_and_d_enhanced_expenditure,omitempty"`                        // 660
	CreativeEnhancedExpenditure                    *float64 `json:"creative_enhanced_expenditure,omitempty"`                       // 665
	RAndDAndCreativeEnhancedExpenditure            *float64 `json:"r_and_d_and_creative_enhanced_expenditure,omitempty"`           // 670
	RAndDEnhancedExpenditureSMEOnWorkSubcontracted *float64 `json:"r_and_d_enhanced_expenditure_sme_work_subcontracted,omitempty"` // 675
	VaccinesResearchExpenditure                    *float64 `json:"vaccines_research_expenditure,omitempty"`                       // 680
	TotalEnhancedExpenditure                       *float64 `json:"total_enhanced_expenditure,omitempty"`                          // 685
}

type CapitalAllowances struct {
	AnnualInvestmentAllowance *float64 `json:"annual_investment_allowance,omitempty"` // 690

	// Capital Allowances
	MachineryAndPlantSuperDeduction       *float64 `json:"machinery_and_plant_super_deduction_allowance,omitempty"`        // 691
	MachineryAndPlantSpecialRateAllowance *float64 `json:"machinery_and_plant_special_rate_allowance_allowance,omitempty"` // 693
	MachineryAndPlantSpecialRatePool      *float64 `json:"machinery_and_plant_special_rate_pool_allowance,omitempty"`      // 695
	MachineryAndPlantMainPool             *float64 `json:"machinery_and_plant_main_pool_allowance,omitempty"`              // 705
	StructuresAndBuildings                *float64 `json:"structures_and_buildings_allowance,omitempty"`                   // 711
	BusinessPremisesRenovation            *float64 `json:"business_premises_renovation_allowance,omitempty"`               // 715
	OtherAllowancesAndCharges             *float64 `json:"other_allowances_and_charges_allowance,omitempty"`               // 725
	ElectricChargePoints                  *float64 `json:"electric_charge_points_allowance,omitempty"`                     // 713
	EnterpriseZones                       *float64 `json:"enterprise_zones_allowance,omitempty"`                           // 721
	ZeroEmissionsGoodsVehicles            *float64 `json:"zero_emissions_goods_vehicles_allowance,omitempty"`              // 723
	ZeroEmissionsCars                     *float64 `json:"zero_emissions_cars_allowance,omitempty"`                        // 726

	// Balancing Charges
	MachineryAndPlantSuperDeductionBalancing       *float64 `json:"machinery_and_plant_super_deduction_balancing,omitempty"`        // 692
	MachineryAndPlantSpecialRateAllowanceBalancing *float64 `json:"machinery_and_plant_special_rate_allowance_balancing,omitempty"` // 694
	MachineryAndPlantSpecialRatePoolBalancing      *float64 `json:"machinery_and_plant_special_rate_pool_balancing,omitempty"`      // 700
	MachineryAndPlantMainPoolBalancing             *float64 `json:"machinery_and_plant_main_pool_balancing,omitempty"`              // 710
	BusinessPremisesRenovationBalancing            *float64 `json:"business_premises_renovation_balancing,omitempty"`               // 720
	OtherAllowancesAndChargesBalancing             *float64 `json:"other_allowances_and_charges_balancing,omitempty"`               // 730
	ElectricChargePointsBalancing                  *float64 `json:"electric_charge_points_balancing,omitempty"`                     // 714
	EnterpriseZonesBalancing                       *float64 `json:"enterprise_zones_balancing,omitempty"`                           // 722
	ZeroEmissionsGoodsVehiclesBalancing            *float64 `json:"zero_emissions_goods_vehicles_balancing,omitempty"`              // 724
	ZeroEmissionsCarsBalancing                     *float64 `json:"zero_emissions_cars_balancing,omitempty"`                        // 727

	// Qualifying expenditure
	QualifyingAnnualInvestmentAllowance                      *float64 `json:"qualifying_annual_investment_allowance,omitempty"`                          // 735
	QualifyingStructuresAndBuildings                         *float64 `json:"qualifying_structures_and_buildings,omitempty"`                             // 736
	QualifyingBusinessPremisesRenovation                     *float64 `json:"qualifying_business_premises_renovation,omitempty"`                         // 740
	QualifyingBusinessPremisesRenovationBalancing            *float64 `json:"qualifying_business_premises_renovation_balancing,omitempty"`               // 745
	QualifyingMachineryAndPlantSuperDeduction                *float64 `json:"qualifying_machinery_and_plant_super_deduction,omitempty"`                  // 741
	QualifyingMachineryAndPlantSuperDeductionBalancing       *float64 `json:"qualifying_machinery_and_plant_super_deduction_balancing,omitempty"`        // 742
	QualifyingMachineryAndPlantSpecialRateAllowance          *float64 `json:"qualifying_machinery_and_plant_special_rate_allowance,omitempty"`           // 743
	QualifyingMachineryAndPlantSpecialRateAllowanceBalancing *float64 `json:"qualifying_machinery_and_plant_special_rate_allowance_balancing,omitempty"` // 744
	QualifyingOtherAllowancesAndCharges                      *float64 `json:"qualifying_other_allowances_and_charges,omitempty"`                         // 750
	QualifyingOtherAllowancesAndChargesBalancing             *float64 `json:"qualifying_other_allowances_and_charges_balancing,omitempty"`               // 755
	QualifyingElectricChargePoints                           *float64 `json:"qualifying_electric_charge_points,omitempty"`                               // 737
	QualifyingElectricChargePointsBalancing                  *float64 `json:"qualifying_electric_charge_points_balancing,omitempty"`                     // 738
	QualifyingEnterpriseZones                                *float64 `json:"qualifying_enterprise_zones,omitempty"`                                     // 746
	QualifyingEnterpriseZonesBalancing                       *float64 `json:"qualifying_enterprise_zones_balancing,omitempty"`                           // 747
	QualifyingZeroEmissionsGoodsVehicles                     *float64 `json:"qualifying_zero_emissions_goods_vehicles,omitempty"`                        // 748
	QualifyingZeroEmissionsGoodsVehiclesBalancing            *float64 `json:"qualifying_zero_emissions_goods_vehicles_balancing,omitempty"`              // 749
	QualifyingZeroEmissionsCars                              *float64 `json:"qualifying_zero_emissions_cars,omitempty"`                                  // 751
	QualifyingZeroEmissionsCarsBalancing                     *float64 `json:"qualifying_zero_emissions_cars_balancing,omitempty"`                        // 752

	MachineryAndPlantFirstYearAllowanceClaimed           *float64 `json:"machinery_and_plant_first_year_allowance_claimed,omitempty"`           // 760
	DesignatedEnvironmentallyFriendlyMachinery           *float64 `json:"designated_environmentally_friendly_machinery,omitempty"`              // 765
	MachineryAndPlantOnLongLifeAssets                    *float64 `json:"machinery_and_plant_on_long_life_assets,omitempty"`                    // 770
	QualifyingExpenditureStructuresAndBuildings          *float64 `json:"qualifying_expenditure_structures_and_buildings,omitempty"`            // 771
	QualifyingExpenditureMachineryAndPlantSuperDeduction *float64 `json:"qualifying_expenditure_machinery_and_plant_super_deduction,omitempty"` // 772
	QualifyingExpenditureMachineryAndPlantSpecialRate    *float64 `json:"qualifying_expenditure_machinery_and_plant_special_rate,omitempty"`    // 773
	OtherMachineryAndPlant                               *float64 `json:"other_machinery_and_plant,omitempty"`                                  // 775
}

type LossesDeficitsAndExcessAmounts struct { // 780-858
	LossesOfTradesWhollyOrPartlyInUK                         *float64 `json:"losses_of_trades_wholly_or_partly_in_uk,omitempty"`                            // 780
	LossesOfTradesWhollyOrPartlyInUKMaxForGroupRelief        *float64 `json:"losses_of_trades_wholly_or_partly_in_uk_max_for_group_relief,omitempty"`       // 785
	LossesOfTradesWhollyOutsideUK                            *float64 `json:"losses_of_trades_wholly_outside_uk,omitempty"`                                 // 790
	NonTradeDeficitsOnLoanRelationships                      *float64 `json:"non_trade_deficits_on_loan_relationships,omitempty"`                           // 795
	NonTradeDeficitsOnLoanRelationshipsMaxForGroupRelief     *float64 `json:"non_trade_deficits_on_loan_relationships_max_for_group_relief,omitempty"`      // 800
	UKPropertyBusinessLosses                                 *float64 `json:"uk_property_business_losses_amount,omitempty"`                                 // 805
	UKPropertyBusinessLossesMaxForGroupRelief                *float64 `json:"uk_property_business_losses_max_for_group_relief,omitempty"`                   // 810
	OverseasPropertyBusinessLosses                           *float64 `json:"overseas_property_business_losses,omitempty"`                                  // 815
	LossesFromMiscellaneousTransactions                      *float64 `json:"losses_from_miscellaneous_transactions,omitempty"`                             // 820
	CapitalLosses                                            *float64 `json:"capital_losses,omitempty"`                                                     // 825
	NonTradingLossesOnIntangibleFixedAssets                  *float64 `json:"non_trading_losses_on_intangible_fixed_assets_amount,omitempty"`               // 830
	NonTradingLossesOnIntangibleFixedAssetsMaxForGroupRelief *float64 `json:"non_trading_losses_on_intangible_fixed_assets_max_for_group_relief,omitempty"` // 835
	NonTradeCapitalAllowancesMaxForGroupRelief               *float64 `json:"non_trade_capital_allowances_max_for_group_relief,omitempty"`                  // 840
	QualifyingDonationsMaxForGroupRelief                     *float64 `json:"qualifying_donations_max_for_group_relief,omitempty"`                          // 845
	ManagementExpensesAmount                                 *float64 `json:"management_expenses_amount,omitempty"`                                         // 850
	ManagementExpensesMaxForGroupRelief                      *float64 `json:"management_expenses_max_for_group_relief,omitempty"`                           // 855
	GroupReliefNITradingLossesAgainstUKProfits               *float64 `json:"group_relief_ni_trading_losses_against_uk_profits,omitempty"`                  // 856
	GroupReliefNITradingLossesAgainstNIProfits               *float64 `json:"group_relief_ni_trading_losses_against_ni_profits,omitempty"`                  // 857
	GroupReliefUKLossesAgainstNIProfits                      *float64 `json:"group_relief_uk_losses_against_ni_profits,omitempty"`                          // 858
}

type OverpaymentsAndRepayments struct {
	SmallRepayments                                *float64 `json:"small_repayments,omitempty"`                                      // 860
	RepaymentOfCorporationTax                      *float64 `json:"repayment_of_corporation_tax,omitempty"`                          // 865
	RepaymentOfIncomeTax                           *float64 `json:"repayment_of_income_tax,omitempty"`                               // 870
	PayableResearchAndDevelopmentTaxCredit         *float64 `json:"payable_research_and_development_tax_credit,omitempty"`           // 875
	PayableResearchAndDevelopmentExpenditureCredit *float64 `json:"payable_research_and_development_expenditure_credit,omitempty"`   // 880
	PayableCreativeTaxCredit                       *float64 `json:"payable_creative_tax_credit,omitempty"`                           // 885
	PayableLandRemediationOrLifeAssuranceTaxCredit *float64 `json:"payable_land_remediation_or_life_assurance_tax_credit,omitempty"` // 890
	PayableCapitalAllowancesFirstYearTaxCredit     *float64 `json:"payable_capital_allowances_first_year_tax_credit,omitempty"`      // 895
	AmountSurrendered                              *float64 `json:"amount_surrendered,omitempty"`                                    // 900
	JointNoticeAttached                            *bool    `json:"joint_notice_attached,omitempty"`                                 // 905
	JointNoticeWillFollow                          *bool    `json:"joint_notice_will_follow,omitempty"`                              // 910
	StopRepaymentUntilNotice                       *float64 `json:"stop_repayment_until_notice,omitempty"`                           // 915
	NominatedPersonStatus                          *string  `json:"nominated_person_status,omitempty"`                               // 945
	NominatedPersonName                            *string  `json:"nominated_person_name,omitempty"`                                 // 955
	NominatedPersonAddress                         *string  `json:"nominated_person_address,omitempty"`                              // 960
	NominatedPersonReference                       *string  `json:"nominated_person_reference,omitempty"`                            // 965

	BankDetails *BankDetails `json:"bank_details,omitempty"`
}

type BankDetails struct {
	BankName                 *string `json:"bank_name,omitempty"`                  // 920
	BranchSortCode           *string `json:"branch_sort_code,omitempty"`           // 925
	AccountNumber            *string `json:"account_number,omitempty"`             // 930
	NameOfAccount            *string `json:"name_of_account,omitempty"`            // 935
	BuildingSocietyReference *string `json:"building_society_reference,omitempty"` // 940
}

type Declaration struct {
	CompanyName *string `json:"company_name,omitempty"` // 950
	Name        *string `json:"name,omitempty"`         // 975
	Date        *string `json:"date,omitempty"`         // 980
}

// CT600Data wraps all the separate parts of the CT600 return.
type CT600Data struct {
	CompanyInfo          *CompanyInfo          `json:"company_info,omitempty"`
	AboutThisReturn      *AboutThisReturn      `json:"about_this_return,omitempty"`
	Income               *Income               `json:"income,omitempty"`
	ChargeableGains      *ChargeableGains      `json:"chargeable_gains,omitempty"`
	DeductionsAndReliefs *DeductionsAndReliefs `json:"deductions_and_reliefs,omitempty"`
	// TaxCalculation is derived server-side and excluded from request JSON.
	TaxCalculation                      *TaxCalculation                      `json:"-"`
	ReliefsAndDeductions                *ReliefsAndDeductions                `json:"reliefs_and_deductions,omitempty"`
	TaxReconciliation                   *TaxReconciliation                   `json:"tax_reconciliation,omitempty"`
	Indicators                          *Indicators                          `json:"indicators,omitempty"`
	InformationAboutEnhancedExpenditure *InformationAboutEnhancedExpenditure `json:"information_about_enhanced_expenditure,omitempty"`
	CapitalAllowances                   *CapitalAllowances                   `json:"capital_allowances,omitempty"`
	LossesDeficitsAndExcessAmounts      *LossesDeficitsAndExcessAmounts      `json:"losses_deficits_and_excess_amounts,omitempty"`
	OverpaymentsAndRepayments           *OverpaymentsAndRepayments           `json:"overpayments_and_repayments,omitempty"`
	Declaration                         *Declaration                         `json:"declaration,omitempty"`
	ExtraFields                         *ExtraFields                         `json:"extra_fields,omitempty"`
}

// Normalize ensures all nil pointer sub-struct fields are initialized to empty
// structs so that the accounts HTML template can safely access their fields
// without nil-pointer panics.
func (d *CT600Data) Normalize() {
	if d.CompanyInfo == nil {
		d.CompanyInfo = &CompanyInfo{}
	}
	if d.AboutThisReturn == nil {
		d.AboutThisReturn = &AboutThisReturn{}
	}
	if d.AboutThisReturn.SupplementaryPages == nil {
		d.AboutThisReturn.SupplementaryPages = &SupplementaryPages{}
	}
	// Box 80: every return this service files carries the generated iXBRL
	// accounts and computations attachment, so the box is always ticked.
	attached := true
	d.AboutThisReturn.AttachedAccountsAndComputationsForThisPeriod = &attached
	if d.Income == nil {
		d.Income = &Income{}
	}
	if d.ChargeableGains == nil {
		d.ChargeableGains = &ChargeableGains{}
	}
	if d.DeductionsAndReliefs == nil {
		d.DeductionsAndReliefs = &DeductionsAndReliefs{}
	}
	if d.TaxCalculation == nil {
		d.TaxCalculation = &TaxCalculation{}
	}
	if d.ReliefsAndDeductions == nil {
		d.ReliefsAndDeductions = &ReliefsAndDeductions{}
	}
	if d.TaxReconciliation == nil {
		d.TaxReconciliation = &TaxReconciliation{}
	}
	if d.Indicators == nil {
		d.Indicators = &Indicators{}
	}
	if d.InformationAboutEnhancedExpenditure == nil {
		d.InformationAboutEnhancedExpenditure = &InformationAboutEnhancedExpenditure{}
	}
	if d.CapitalAllowances == nil {
		d.CapitalAllowances = &CapitalAllowances{}
	}
	if d.LossesDeficitsAndExcessAmounts == nil {
		d.LossesDeficitsAndExcessAmounts = &LossesDeficitsAndExcessAmounts{}
	}
	if d.OverpaymentsAndRepayments == nil {
		d.OverpaymentsAndRepayments = &OverpaymentsAndRepayments{}
	}
	if d.OverpaymentsAndRepayments.BankDetails == nil {
		d.OverpaymentsAndRepayments.BankDetails = &BankDetails{}
	}
	if d.Declaration == nil {
		d.Declaration = &Declaration{}
	}
	if d.ExtraFields == nil {
		d.ExtraFields = &ExtraFields{}
	}
}

type ExtraFields struct {
	PutAnXInBox655IfTheClaimIsMadeByALargeCompany                     *bool    `json:"putanxinbox655iftheclaimismadebyalargecompany,omitempty"`                     // 655
	NiEmployer                                                        *bool    `json:"niemployer,omitempty"`                                                        // 7
	PutAnXInBox455IfBox450IncludesAnUnderlyingRateReliefClaim         *bool    `json:"putanxinbox455ifbox450includesanunderlyingratereliefclaim,omitempty"`         // 455
	NorthernIrelandForm                                               *bool    `json:"northernirelandform,omitempty"`                                               // 125
	SelfAssessmentOfTaxPayable                                        *float64 `json:"selfassessmentoftaxpayable,omitempty"`                                        // 528
	CreativesCoreExpenditure                                          *float64 `json:"creativescoreexpenditure,omitempty"`                                          // 663
	NiTradingActivity                                                 *bool    `json:"nitradingactivity,omitempty"`                                                 // 5
	TaxOverpaidIncludingSurplusOrPayableCredits                       *float64 `json:"taxoverpaidincludingsurplusorpayablecredits,omitempty"`                       // 605
	ResidentialPropertyDeveloperTaxRpdtPayable                        *float64 `json:"residentialpropertydevelopertaxrpdtpayable,omitempty"`                        // 497
	CorporationTaxChargeable                                          *float64 `json:"corporationtaxchargeable,omitempty"`                                          // 440
	EnergyOilAndGasProfitsLevyEogplAmountsLiable                      *float64 `json:"energyoilandgasprofitslevyeogplamountsliable,omitempty"`                      // 986
	TotalOfDeductionsAndReliefs                                       *float64 `json:"totalofdeductionsandreliefs,omitempty"`                                       // 295
	UkPropertyBusinessLossesForThisOrPreviousAccountingPeriod         *float64 `json:"ukpropertybusinesslossesforthisorpreviousaccountingperiod,omitempty"`         // 250
	NumberOfAssociatedCompaniesInThisPeriod                           *int     `json:"numberofassociatedcompaniesinthisperiod,omitempty"`                           // 326
	FullExpensing                                                     *float64 `json:"fullexpensing,omitempty"`                                                     // 733
	LoansAndArrangementsToParticipatorsByCloseCompanies               *bool    `json:"loansandarrangementstoparticipatorsbyclosecompanies,omitempty"`               // 95
	EogplPayable                                                      *float64 `json:"eogplpayable,omitempty"`                                                      // 501
	NumberOfAssociatedCompaniesInTheSecondFinancialYear               int      `json:"numberofassociatedcompaniesinthesecondfinancialyear,omitempty"`               // 328
	IncomeFromAPropertyBusiness                                       *float64 `json:"incomefromapropertybusiness,omitempty"`                                       // 190
	EglPayable                                                        *float64 `json:"eglpayable,omitempty"`                                                        // 502
	ThisReturnContainsEstimatedFigures                                *bool    `json:"thisreturncontainsestimatedfigures,omitempty"`                                // 55
	NumberOfAssociatedCompaniesInTheFirstFinancialYear                int      `json:"numberofassociatedcompaniesinthefirstfinancialyear,omitempty"`                // 327
	WillFollow                                                        *bool    `json:"willfollow,omitempty"`                                                        // 910
	Insurance                                                         *bool    `json:"insurance,omitempty"`                                                         // 110
	CompensatingAdjustmentClaimed                                     *bool    `json:"compensatingadjustmentclaimed,omitempty"`                                     // 70
	ResearchAndDevelopment                                            *bool    `json:"researchanddevelopment,omitempty"`                                            // 142
	GroupAndConsortium                                                *bool    `json:"groupandconsortium,omitempty"`                                                // 106
	SupplementaryChargeInRespectOfRingFenceTrades                     *bool    `json:"supplementarychargeinrespectofringfencetrades,omitempty"`                     // 135
	ARepaymentIsDueForThisReturnPeriod                                *bool    `json:"arepaymentisdueforthisreturnperiod,omitempty"`                                // 40
	RestitutionTax                                                    *bool    `json:"restitutiontax,omitempty"`                                                    // 141
	TotalReliefsAndDeductionInTermsOfTax                              *float64 `json:"totalreliefsanddeductionintermsoftax,omitempty"`                              // 470
	IAttachAccountsAndComputationsForADifferentPeriod                 *bool    `json:"iattachaccountsandcomputationsforadifferentperiod,omitempty"`                 // 85
	NotCurrentlyUsed                                                  *float64 `json:"notcurrentlyused,omitempty"`                                                  // 535
	FullExpensing_734                                                 *float64 `json:"fullexpensing_734,omitempty"`                                                 // 734
	PayableAudioVisualExpenditureCreditAndVideoGamesExpenditureCredit *float64 `json:"payableaudiovisualexpenditurecreditandvideogamesexpenditurecredit,omitempty"` // 886
	CharitiesAndCommunityAmateurSportsClubsCascs                      *bool    `json:"charitiesandcommunityamateursportsclubscascs,omitempty"`                      // 115
	HasWrittenDownOrSoldIntangibleAssets                              *bool    `json:"haswrittendownorsoldintangibleassets,omitempty"`                              // 640
	TaxOutstanding                                                    *float64 `json:"taxoutstanding,omitempty"`                                                    // 600
	CorporationTax                                                    *float64 `json:"corporationtax,omitempty"`                                                    // 430
	TotalTurnoverFromTrade                                            *float64 `json:"totalturnoverfromtrade,omitempty"`                                            // 145
	TheJointNoticeIsAttached                                          *bool    `json:"thejointnoticeisattached,omitempty"`                                          // 905
	MakingMoreThanOneReturnForThisCompanyNow                          *bool    `json:"makingmorethanonereturnforthiscompanynow,omitempty"`                          // 50
	HasMadeCrossBorderRoyaltyPayments                                 *bool    `json:"hasmadecrossborderroyaltypayments,omitempty"`                                 // 645
	SpecialCircumstances                                              *bool    `json:"specialcircumstances,omitempty"`                                              // 8
	CompanyPartOfAGroupThatIsNotSmall                                 *bool    `json:"companypartofagroupthatisnotsmall,omitempty"`                                 // 60
	ProfitsBeforeQualifyingDonationsAndGroupRelief                    *float64 `json:"profitsbeforequalifyingdonationsandgrouprelief,omitempty"`                    // 300
	FreeportsAndInvestmentZones                                       *bool    `json:"freeportsandinvestmentzones,omitempty"`                                       // 143
	NoticeOfDisclosableAvoidanceSchemes                               *bool    `json:"noticeofdisclosableavoidanceschemes,omitempty"`                               // 65
	YesGoods                                                          *bool    `json:"yesgoods,omitempty"`                                                          // 618
	TradingLossesBroughtForwardSetAgainstTradingProfits               *float64 `json:"tradinglossesbroughtforwardsetagainsttradingprofits,omitempty"`               // 160
	NetCorporationTaxLiability                                        *float64 `json:"netcorporationtaxliability,omitempty"`                                        // 475
	TonnageTax                                                        *bool    `json:"tonnagetax,omitempty"`                                                        // 120
	CompanyQualifiesForSmeExemption                                   *bool    `json:"companyqualifiesforsmeexemption,omitempty"`                                   // 75
	ElectricityGeneratorLevyEglExceptionalGenerationReceipts          *float64 `json:"electricitygeneratorlevyeglexceptionalgenerationreceipts,omitempty"`          // 987
	DisclosureOfTaxAvoidanceSchemes                                   *bool    `json:"disclosureoftaxavoidanceschemes,omitempty"`                                   // 140
	ClaimOrReliefAffectingAnEarlierPeriod                             *bool    `json:"claimorreliefaffectinganearlierperiod,omitempty"`                             // 45
	TaxChargeable                                                     *float64 `json:"taxchargeable,omitempty"`                                                     // 510
	RdExpenditureQualifyingForSmeRdIntensiveSmeRelief                 *float64 `json:"rdexpenditurequalifyingforsmerdintensivesmerelief,omitempty"`                 // 659
	PutAnXInBox653IfTheClaimIsMadeByAnRdIntensiveSme                  *bool    `json:"putanxinbox653iftheclaimismadebyanrdintensivesme,omitempty"`                  // 653
	RingFenceSupplementaryChargeIncluded                              *float64 `json:"ringfencesupplementarychargeincluded,omitempty"`                              // 590
	YesGoods_616                                                      *bool    `json:"yesgoods_616,omitempty"`                                                      // 616
	YesGoods_617                                                      *bool    `json:"yesgoods_617,omitempty"`                                                      // 617
	IsWithinAGroupPaymentsArrangementForThePeriod                     *bool    `json:"iswithinagrouppaymentsarrangementfortheperiod,omitempty"`                     // 635
	FullExpensing_688                                                 *float64 `json:"fullexpensing_688,omitempty"`                                                 // 688
	Sme                                                               *bool    `json:"sme,omitempty"`                                                               // 6
	FullExpensing_689                                                 *float64 `json:"fullexpensing_689,omitempty"`                                                 // 689
	CrossBorderRoyalties                                              *bool    `json:"crossborderroyalties,omitempty"`                                              // 130
	NumberOf51GroupCompanies                                          *float64 `json:"numberof51groupcompanies,omitempty"`                                          // 625

	// Fields not captured elsewhere
	ChargingAtSmallProfitRateOrMarginalRelief   *bool    `json:"charging_at_small_profit_rate_or_marginal_relief,omitempty"` // 329
	AVECAndVGECCredit                           *float64 `json:"avec_and_vgec_credit,omitempty"`                             // 541
	AVECAndVGECSurrenderedToThisCompany         *float64 `json:"avec_and_vgec_surrendered_to_this_company,omitempty"`        // 614
	RDClaimNotificationFormSubmitted            *bool    `json:"rd_claim_notification_form_submitted,omitempty"`             // 656
	RDAdditionalInformationFormSubmitted        *bool    `json:"rd_additional_information_form_submitted,omitempty"`         // 657
	CreativesAdditionalInformationFormSubmitted *bool    `json:"creatives_additional_information_form_submitted,omitempty"`  // 658
	RDPayableCreditConditionApplicable          *bool    `json:"rd_payable_credit_condition_applicable,omitempty"`           // 943
}
