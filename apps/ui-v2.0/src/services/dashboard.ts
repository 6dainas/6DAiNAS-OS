import { dashboardFixture } from '@/data/dashboard.fixture'
import type { DashboardSnapshot } from '@/types/dashboard'

export interface DashboardService {
  getSnapshot(): Promise<DashboardSnapshot>
}

class MockDashboardService implements DashboardService {
  async getSnapshot(): Promise<DashboardSnapshot> {
    return structuredClone(dashboardFixture)
  }
}

export const dashboardService: DashboardService = new MockDashboardService()
