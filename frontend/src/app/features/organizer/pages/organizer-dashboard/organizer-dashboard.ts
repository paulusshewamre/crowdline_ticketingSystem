import { Component, inject, OnInit } from '@angular/core';
import { RouterLink } from '@angular/router';

import { NotificationCenterService } from '../../../../core/services/notification-center.service';
import { OrganizerContextService } from '../../../../core/services/organizer-context.service';

@Component({
  standalone: true,
  imports: [RouterLink],
  selector: 'app-organizer-dashboard',
  styleUrl: './organizer-dashboard.css',
  templateUrl: './organizer-dashboard.html',
})
export class OrganizerDashboard implements OnInit {
  protected readonly organizerContext = inject(OrganizerContextService);
  protected readonly notificationCenter = inject(NotificationCenterService);

  ngOnInit(): void {
    void this.organizerContext.ensureApprovalStatus();
  }
}
