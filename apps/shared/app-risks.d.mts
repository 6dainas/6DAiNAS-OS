export interface AppRisk { service: string; code: string; detail: string }
export interface RiskLine { code: string; text: string; details: string[] }
export declare const RISK_TEXT: Record<string, string>
export declare function appRisks(compose: unknown): AppRisk[]
export declare function riskSummary(compose: unknown): RiskLine[]
